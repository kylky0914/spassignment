package config_test

import (
	"testing"

	"github.com/kylky0914/spassignment/api/internal/config"
)

func TestLoad(t *testing.T) {
	tests := []struct {
		name        string
		databaseURL string
		port        string
		corsOrigin  string
		wantErr     bool
		wantPort    string
	}{
		{
			name:        "database url set, port defaulted",
			databaseURL: "postgres://user:pass@localhost:5432/assets",
			port:        "",
			wantPort:    "8080",
		},
		{
			name:        "database url and port both set",
			databaseURL: "postgres://user:pass@localhost:5432/assets",
			port:        "9090",
			wantPort:    "9090",
		},
		{
			name:        "CORS_ALLOWED_ORIGIN is passed through unchanged",
			databaseURL: "postgres://user:pass@localhost:5432/assets",
			port:        "9090",
			corsOrigin:  "https://spassignment.pages.dev",
			wantPort:    "9090",
		},
		{
			name:        "missing database url returns an error",
			databaseURL: "",
			port:        "9090",
			wantErr:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("DATABASE_URL", tt.databaseURL)
			t.Setenv("PORT", tt.port)
			t.Setenv("CORS_ALLOWED_ORIGIN", tt.corsOrigin)

			cfg, err := config.Load()

			if tt.wantErr {
				if err == nil {
					t.Fatal("Load() error = nil, want an error")
				}
				return
			}

			if err != nil {
				t.Fatalf("Load() unexpected error: %v", err)
			}
			if cfg.DatabaseURL != tt.databaseURL {
				t.Errorf("DatabaseURL = %q, want %q", cfg.DatabaseURL, tt.databaseURL)
			}
			if cfg.Port != tt.wantPort {
				t.Errorf("Port = %q, want %q", cfg.Port, tt.wantPort)
			}
			if cfg.CORSAllowedOrigin != tt.corsOrigin {
				t.Errorf("CORSAllowedOrigin = %q, want %q", cfg.CORSAllowedOrigin, tt.corsOrigin)
			}
		})
	}
}
