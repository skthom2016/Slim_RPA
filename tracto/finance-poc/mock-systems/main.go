// Command finance-mock-systems runs the dummy outside systems of the finance proof of concept,
// process B: three online giving portals, a bank statement API and a donation management system
// API. Their data is in the PostgreSQL database named by DATABASE_URL (finance_poc), created and
// seeded on first start.
//
//	5201 BrightGive        giving portal (web pages, sign-in)
//	5202 OpenHeart         giving portal
//	5203 Kindly Collect    giving portal
//	5204 Bank              statement API (API key)
//	5205 Donation system   API (API key for writes); POST /api/reset restores the seed
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"tracto/finance-mock-systems/internal/apis"
	"tracto/finance-mock-systems/internal/data"
	"tracto/finance-mock-systems/internal/envfile"
	"tracto/finance-mock-systems/internal/pgdb"
	"tracto/finance-mock-systems/internal/portals"
)

func env(name, def string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return def
}

func main() {
	for _, p := range []string{filepath.Join(filepath.Dir(os.Args[0]), ".env"), ".env"} {
		if found, err := envfile.Load(p); err != nil {
			log.Fatalf("reading %s: %v", p, err)
		} else if found {
			log.Printf("settings loaded from %s", p)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	db, err := pgdb.Open(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	if err := data.Migrate(ctx, db); err != nil {
		log.Fatalf("create the tables: %v", err)
	}
	if empty, err := data.Empty(ctx, db); err != nil {
		log.Fatal(err)
	} else if empty {
		if err := data.Reset(ctx, db); err != nil {
			log.Fatal(err)
		}
		log.Print("first start: demo data seeded")
	}
	cancel()

	base, _ := strconv.Atoi(env("MOCK_BASE_PORT", "5201"))
	bankKey := env("MOCK_BANK_API_KEY", "demo-bank-key")
	donsysKey := env("MOCK_DONSYS_API_KEY", "demo-donsys-key")
	account := env("MOCK_BANK_ACCOUNT", "DEMO-ORG-0001")

	donsys := http.NewServeMux()
	donsys.Handle("/api/donations", apis.DonationSystem(db, donsysKey))
	donsys.Handle("/api/donations/", apis.DonationSystem(db, donsysKey))
	donsys.HandleFunc("POST /api/reset", func(w http.ResponseWriter, r *http.Request) {
		if err := data.Reset(r.Context(), db); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		log.Print("demo data reset: portals, bank and donation system back to the seed")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"message":"Portals, bank and donation system reset to the seed."}`))
	})
	donsys.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(`{"status":"ok"}`)) })

	servers := []struct {
		name string
		port int
		h    http.Handler
	}{
		{"BrightGive portal", base, portals.New("brightgive", db).Handler()},
		{"OpenHeart portal", base + 1, portals.New("openheart", db).Handler()},
		{"Kindly Collect portal", base + 2, portals.New("kindly", db).Handler()},
		{"Bank API", base + 3, apis.Bank(db, account, bankKey)},
		{"Donation system API", base + 4, donsys},
	}
	errs := make(chan error, len(servers))
	for _, s := range servers {
		addr := "127.0.0.1:" + strconv.Itoa(s.port)
		log.Printf("%-22s http://%s", s.name, addr)
		go func(h http.Handler) { errs <- (&http.Server{Addr: addr, Handler: h}).ListenAndServe() }(s.h)
	}
	log.Fatal(<-errs)
}
