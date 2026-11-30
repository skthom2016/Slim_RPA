// Package settings reads the SIS service's settings from the environment.
package settings

import (
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// Settings holds every setting of the service. Credentials are not here: a main job passes them
// with each start call.
type Settings struct {
	Port        string
	DatabaseURL string
	Schema      string

	Root           string // SIS_DEMO_ROOT: where every flow reads and writes files
	ConfigDir      string // SIS_CONFIG_DIR: the configuration workbooks
	ScenarioPath   string // SIS_SCENARIO: scenario.json, used by the stub extractor
	DemoOutDir     string // SIS_DEMO_OUT: the generated PDFs, hashed by the stub extractor
	IntegrationURL string
	FusionURL      string
	SheetURL       string // the sheet service, which reads the configuration workbooks

	ExtractionURL    string
	ExtractionPrompt string
	ExtractionMode   string // live or stub

	Zone *time.Location

	// BankCheckRetry, when set, overrides the retry interval of the bank check workbook setting.
	BankCheckRetry time.Duration
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// Load reads the settings.
func Load() (Settings, error) {
	zoneName := env("SIS_TIMEZONE", "Asia/Kolkata")
	zone, err := time.LoadLocation(zoneName)
	if err != nil {
		zone = time.FixedZone("IST", 5*3600+1800)
	}
	s := Settings{
		Port:             env("SIS_PORT", "5120"),
		DatabaseURL:      os.Getenv("DATABASE_URL"),
		Schema:           env("SIS_SCHEMA", "sis_demo"),
		Root:             env("SIS_DEMO_ROOT", filepath.Join("..", "sis-mock", "run-data")),
		ConfigDir:        env("SIS_CONFIG_DIR", filepath.Join("..", "sis-mock", "config")),
		ScenarioPath:     env("SIS_SCENARIO", filepath.Join("..", "sis-mock", "demo-data", "scenario.json")),
		DemoOutDir:       env("SIS_DEMO_OUT", filepath.Join("..", "sis-mock", "demo-data", "out")),
		IntegrationURL:   env("INTEGRATION_URL", "http://127.0.0.1:5110"),
		FusionURL:        env("MOCK_FUSION_URL", "http://127.0.0.1:5130"),
		SheetURL:         env("SHEET_SERVICE_URL", "http://127.0.0.1:5090"),
		ExtractionURL:    env("EXTRACTION_URL", "http://127.0.0.1:8080"),
		ExtractionPrompt: env("EXTRACTION_PROMPT_ID", "payment-advice"),
		ExtractionMode:   env("EXTRACTION_MODE", "stub"),
		Zone:             zone,
	}
	if v := os.Getenv("BANKCHECK_RETRY_SECONDS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			s.BankCheckRetry = time.Duration(n) * time.Second
		}
	}
	if abs, err := filepath.Abs(s.Root); err == nil {
		s.Root = abs
	}
	return s, nil
}
