// SIS service: the payment advice flows and the demo reconciler.
package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"tracto/sis-service/internal/envfile"
	"tracto/sis-service/internal/flows"
	"tracto/sis-service/internal/server"
	"tracto/sis-service/internal/settings"
	"tracto/sis-service/internal/store"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if exe, err := os.Executable(); err == nil {
		_, _ = envfile.Load(filepath.Join(filepath.Dir(exe), ".env"))
	}
	_, _ = envfile.Load(".env")

	s, err := settings.Load()
	if err != nil {
		log.Error("settings", "error", err.Error())
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	st, err := store.Open(ctx, s.DatabaseURL, s.Schema)
	cancel()
	if err != nil {
		log.Error("database", "error", err.Error())
		os.Exit(1)
	}
	defer st.Close()

	srv := &server.Server{Env: flows.NewEnv(s, st, log)}
	addr := "127.0.0.1:" + s.Port
	log.Info("SIS service listening", "addr", addr, "extractionMode", s.ExtractionMode, "root", s.Root)
	if err := http.ListenAndServe(addr, srv.Handler()); err != nil {
		log.Error("server", "error", err.Error())
		os.Exit(1)
	}
}
