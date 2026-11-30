// Invoice service: makes every decision of the invoice package demo. It starts the browser
// children through the sheet service, validates reports and documents, merges and reconciles,
// writes the exception report, serves the approval page, sends mail through Microsoft Graph,
// archives and reports. See tracto/docs/invoice-package-demo/.
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"tracto/invoice-service/internal/api"
	"tracto/invoice-service/internal/config"
	"tracto/invoice-service/internal/envfile"
	"tracto/invoice-service/internal/mail"
	"tracto/invoice-service/internal/pg"
	"tracto/invoice-service/internal/store"
)

// loadEnv reads the .env file next to the executable, then the one in the working directory.
// INVOICE_ENV_FILE names a different file. Real environment variables take precedence.
func loadEnv() {
	paths := []string{filepath.Join(filepath.Dir(os.Args[0]), ".env"), ".env"}
	if p := os.Getenv("INVOICE_ENV_FILE"); p != "" {
		paths = []string{p}
	}
	for _, p := range paths {
		found, err := envfile.Load(p)
		if err != nil {
			log.Fatalf("reading %s: %v", p, err)
		}
		if found {
			log.Printf("settings loaded from %s", p)
		}
	}
}

func main() {
	loadEnv()
	cfg := config.FromEnv(os.Getenv)
	db, err := pg.OpenInvoicing(context.Background(), cfg.DatabaseURL, cfg.Schema)
	if err != nil {
		log.Fatalf("opening the database: %v", err)
	}
	st := store.New(db)
	defer st.Close()

	srv := api.New(&api.Server{Mail: mail.NewGraph()})
	log.Printf("Invoice service listening on http://localhost:%s (schema %s)", cfg.Port, cfg.Schema)
	log.Fatal(http.ListenAndServe("127.0.0.1:"+cfg.Port, srv))
}
