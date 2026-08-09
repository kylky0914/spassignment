// Package config loads runtime configuration from environment variables.
// Nothing here is hardcoded — Compose or the shell supplies the values, per
// docs/adr/0009-local-container-topology.md.
package config

import (
	"fmt"
	"os"
)

const defaultPort = "8080"

// Config holds the environment-derived settings the API needs to start.
type Config struct {
	// DatabaseURL is the connection string for the application's own
	// database. Required.
	DatabaseURL string
	// Port is the TCP port the HTTP server listens on. Defaults to 8080.
	Port string
	// CORSAllowedOrigin is the single origin permitted to make cross-origin
	// requests, e.g. the Cloudflare Pages URL in the cloud deployment —
	// see docs/agents/cloud.md. Empty under local Compose, where the
	// frontend and API share an origin via nginx and no CORS header is
	// needed at all.
	CORSAllowedOrigin string
}

// Load reads configuration from the environment and validates it.
// DATABASE_URL must be set; PORT defaults to 8080 when unset.
func Load() (Config, error) {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return Config{}, fmt.Errorf("load config: DATABASE_URL is required")
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = defaultPort
	}

	return Config{
		DatabaseURL:       databaseURL,
		Port:              port,
		CORSAllowedOrigin: os.Getenv("CORS_ALLOWED_ORIGIN"),
	}, nil
}
