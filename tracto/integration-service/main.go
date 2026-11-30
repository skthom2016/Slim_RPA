// Command integration-service serves mail, file and work-item operations for the SIS flows.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"time"

	"tracto/integration-service/internal/api"
	"tracto/integration-service/internal/config"
	"tracto/integration-service/internal/envfile"
	"tracto/integration-service/internal/guard"
	"tracto/integration-service/internal/mail"
	"tracto/integration-service/internal/pg"
	"tracto/integration-service/internal/store"
)

func main() {
	logger := log.New(os.Stderr, "integration-service ", log.LstdFlags)
	if err := run(logger); err != nil {
		logger.Printf("fatal: %v", err)
		os.Exit(1)
	}
}

func run(logger *log.Logger) error {
	// .env in the working directory, then next to the executable; a real variable wins.
	_, _ = envfile.Load(".env")
	if exe, err := os.Executable(); err == nil {
		_, _ = envfile.Load(filepath.Join(filepath.Dir(exe), ".env"))
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if _, err := time.LoadLocation(cfg.Timezone); err != nil {
		return fmt.Errorf("SIS_TIMEZONE %q is not a known time zone", cfg.Timezone)
	}
	g, err := guard.New(cfg.DemoRoot)
	if err != nil {
		return fmt.Errorf("SIS_DEMO_ROOT: %w", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	db, err := pg.OpenIntegration(ctx, cfg.DatabaseURL, cfg.Schema)
	if err != nil {
		return err
	}
	defer db.Close()

	srv := &api.Server{Guard: g, Store: &store.Store{DB: db}, Mail: mail.NewFactory(cfg.GraphBaseURL, cfg.GraphLogin), Log: logger}
	hs := &http.Server{Addr: fmt.Sprintf(":%d", cfg.Port), Handler: srv.Handler(), ReadHeaderTimeout: 15 * time.Second}
	go func() {
		<-ctx.Done()
		sctx, c := context.WithTimeout(context.Background(), 10*time.Second)
		defer c()
		_ = hs.Shutdown(sctx)
	}()
	logger.Printf("listening on :%d, schema %s, run data folder %s", cfg.Port, cfg.Schema, g.Root())
	if err := hs.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
