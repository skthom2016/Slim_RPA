package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"tracto/billing-portal/internal/portal"
)

func TestHealth(t *testing.T) {
	rec := httptest.NewRecorder()
	portal.New(portal.Config{Username: "u", Password: "p"}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != `{"status":"ok"}` {
		t.Fatalf("GET /health = %d %q", rec.Code, rec.Body.String())
	}
}
