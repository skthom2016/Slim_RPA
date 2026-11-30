// Package config reads the invoice service's settings from the environment.
package config

import (
	"os"
	"strings"
)

type Config struct {
	Port            string
	DatabaseURL     string
	Schema          string
	SheetServiceURL string
	OrchestratorURL string
	PublicURL       string
}

// FromEnv reads the settings with getenv (os.Getenv in production), filling in the defaults.
func FromEnv(getenv func(string) string) Config {
	if getenv == nil {
		getenv = os.Getenv
	}
	def := func(k, d string) string {
		if v := strings.TrimSpace(getenv(k)); v != "" {
			return v
		}
		return d
	}
	return Config{
		Port:            def("INVOICE_PORT", "5185"),
		DatabaseURL:     getenv("DATABASE_URL"),
		Schema:          def("INVOICE_SCHEMA", "invoicing"),
		SheetServiceURL: strings.TrimRight(def("SHEET_SERVICE_URL", "http://127.0.0.1:5090"), "/"),
		OrchestratorURL: strings.TrimRight(def("ORCHESTRATOR_URL", "http://127.0.0.1:5080"), "/"),
		PublicURL:       strings.TrimRight(def("INVOICE_PUBLIC_URL", "http://localhost:5185"), "/"),
	}
}
