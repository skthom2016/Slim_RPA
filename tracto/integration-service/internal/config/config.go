// Package config reads the service settings from the environment.
package config

import (
	"fmt"
	"os"
	"strconv"
)

// Config holds the settings.
type Config struct {
	Port         int
	DatabaseURL  string
	Schema       string
	DemoRoot     string
	Timezone     string
	GraphBaseURL string
	GraphLogin   string
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

// Load reads the settings.
func Load() (Config, error) {
	port := 5110
	if v := os.Getenv("INTEGRATION_PORT"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 65535 {
			return Config{}, fmt.Errorf("INTEGRATION_PORT must be a port number")
		}
		port = n
	}
	c := Config{
		Port:         port,
		DatabaseURL:  os.Getenv("DATABASE_URL"),
		Schema:       env("INTEGRATION_SCHEMA", "integration"),
		DemoRoot:     os.Getenv("SIS_DEMO_ROOT"),
		Timezone:     env("SIS_TIMEZONE", "Asia/Kolkata"),
		GraphBaseURL: env("GRAPH_BASE_URL", "https://graph.microsoft.com/v1.0"),
		GraphLogin:   env("GRAPH_LOGIN_URL", "https://login.microsoftonline.com"),
	}
	if c.DatabaseURL == "" {
		return c, fmt.Errorf("DATABASE_URL is not set")
	}
	if c.DemoRoot == "" {
		return c, fmt.Errorf("SIS_DEMO_ROOT is not set")
	}
	return c, nil
}
