// Billing portal: the demo web application that stands in for SAP in the invoice package demo.
// It serves a sign-in page, an invoice report with a CSV export, and an invoice documents page
// whose four PDFs are generated on download. See tracto/docs/invoice-package-demo/.
package main

import (
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"tracto/billing-portal/internal/data"
	"tracto/billing-portal/internal/envfile"
	"tracto/billing-portal/internal/portal"
)

// loadEnv reads the .env file next to the executable, then the one in the working directory.
// BILLING_ENV_FILE names a different file. Real environment variables take precedence.
func loadEnv() {
	paths := []string{filepath.Join(filepath.Dir(os.Args[0]), ".env"), ".env"}
	if p := os.Getenv("BILLING_ENV_FILE"); p != "" {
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
	cfg := portal.Config{Username: os.Getenv("BILLING_USERNAME"), Password: os.Getenv("BILLING_PASSWORD")}
	if cfg.Username == "" || cfg.Password == "" {
		log.Fatal("BILLING_USERNAME and BILLING_PASSWORD must be set (in .env or the environment)")
	}
	port := os.Getenv("BILLING_PORT")
	if port == "" {
		port = "5180"
	}
	log.Printf("Billing portal listening on http://localhost:%s", port)
	log.Fatal(http.ListenAndServe("127.0.0.1:"+port, portal.New(cfg, data.Seed(time.Now()))))
}
