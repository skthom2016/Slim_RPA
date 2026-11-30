package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"tracto/billing-portal/internal/data"
	"tracto/billing-portal/internal/portal"
)

func TestHealth(t *testing.T) {
	rec := httptest.NewRecorder()
	portal.New(portal.Config{Username: "u", Password: "p"}, data.Seed(time.Now())).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != `{"status":"ok"}` {
		t.Fatalf("GET /health = %d %q", rec.Code, rec.Body.String())
	}
}
