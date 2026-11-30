// Billing portal: the demo web application that stands in for SAP in the invoice package demo.
// It serves a sign-in page, an invoice report with a CSV export, and an invoice documents page
// whose four PDFs are generated on download. See tracto/docs/invoice-package-demo/.
package main

import (
	"log"
	"net/http"
	"os"
	"path/filepath"

	"tracto/billing-portal/internal/envfile"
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

func newMux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	return mux
}

func main() {
	loadEnv()
	port := os.Getenv("BILLING_PORT")
	if port == "" {
		port = "5180"
	}
	addr := "127.0.0.1:" + port
	log.Printf("Billing portal listening on http://localhost:%s", port)
	log.Fatal(http.ListenAndServe(addr, newMux()))
}
