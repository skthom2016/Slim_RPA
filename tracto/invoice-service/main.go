// Invoice service: makes every decision of the invoice package demo. It starts the browser
// children through the sheet service, validates reports and documents, merges and reconciles,
// writes the exception report, serves the approval page, sends mail through Microsoft Graph,
// archives and reports. See tracto/docs/invoice-package-demo/.
package main

import (
	"log"
	"net/http"
	"os"
	"path/filepath"

	"tracto/invoice-service/internal/envfile"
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
	port := os.Getenv("INVOICE_PORT")
	if port == "" {
		port = "5185"
	}
	addr := "127.0.0.1:" + port
	log.Printf("Invoice service listening on http://localhost:%s", port)
	log.Fatal(http.ListenAndServe(addr, newMux()))
}
