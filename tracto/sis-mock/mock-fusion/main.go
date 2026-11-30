// Command mock-fusion is a stand-in for the Oracle Fusion report service used by the SIS demo.
package main

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"tracto/sis-mock/internal/envfile"
	"tracto/sis-mock/internal/paths"
)

//go:embed migrations/*.sql
var migrationFS embed.FS

// Config holds the settings read from the environment.
type Config struct {
	Port        string
	DatabaseURL string
	Schema      string
	User        string
	Password    string
	ConfigDir   string
	ScenarioDir string
}

var schemaRe = regexp.MustCompile(`^[a-z_][a-z0-9_]{0,40}$`)

func loadConfig() (Config, error) {
	c := Config{
		Port:        envfile.Get("MOCK_FUSION_PORT", "5130"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
		Schema:      envfile.Get("MOCK_FUSION_SCHEMA", "mockfusion"),
		User:        os.Getenv("FUSION_USER"),
		Password:    os.Getenv("FUSION_PASSWORD"),
		ConfigDir:   paths.Resolve(envfile.Get("MOCK_FUSION_CONFIG_DIR", "config")),
		ScenarioDir: paths.Resolve(envfile.Get("MOCK_FUSION_SCENARIO_DIR", "demo-data/out/fusion")),
	}
	var miss []string
	if c.DatabaseURL == "" {
		miss = append(miss, "DATABASE_URL")
	}
	if c.User == "" {
		miss = append(miss, "FUSION_USER")
	}
	if c.Password == "" {
		miss = append(miss, "FUSION_PASSWORD")
	}
	if len(miss) > 0 {
		return c, fmt.Errorf("missing settings: %s", strings.Join(miss, ", "))
	}
	if !schemaRe.MatchString(c.Schema) {
		return c, fmt.Errorf("MOCK_FUSION_SCHEMA %q is not a valid schema name", c.Schema)
	}
	return c, nil
}

func migrate(ctx context.Context, pool *pgxpool.Pool, schema string) error {
	b, err := migrationFS.ReadFile("migrations/001_init.sql")
	if err != nil {
		return err
	}
	_, err = pool.Exec(ctx, strings.ReplaceAll(string(b), "{{schema}}", schema))
	return err
}

func main() {
	envfile.Load()
	cfg, err := loadConfig()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error: database settings are invalid")
		os.Exit(1)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "error: the database is not reachable")
		os.Exit(1)
	}
	if err := migrate(ctx, pool, cfg.Schema); err != nil {
		fmt.Fprintln(os.Stderr, "error: migration failed:", err)
		os.Exit(1)
	}
	s := newServer(cfg, pool, slog.Default())
	srv := &http.Server{Addr: ":" + cfg.Port, Handler: s.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		sh, c := context.WithTimeout(context.Background(), 5*time.Second)
		defer c()
		_ = srv.Shutdown(sh)
	}()
	slog.Info("mock fusion listening", "port", cfg.Port, "schema", cfg.Schema)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
