// Package config loads process settings from the environment.
// Secrets stay in the environment (.env for local Docker). They are not hardcoded.
package config

import (
	"fmt"
	"os"
	"strings"
)

// Config is the runtime configuration of the backend process.
type Config struct {
	HTTPAddr    string
	DatabaseURL string
	RedisURL    string
}

// Load reads required environment variables.
// DATABASE_URL and REDIS_URL are set by docker-compose for the app container
// and point at the postgres and redis service names, not at the host.
func Load() (Config, error) {
	cfg := Config{
		HTTPAddr:    env("HTTP_ADDR", ":8080"),
		DatabaseURL: strings.TrimSpace(os.Getenv("DATABASE_URL")),
		RedisURL:    strings.TrimSpace(os.Getenv("REDIS_URL")),
	}
	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}
	if cfg.RedisURL == "" {
		return Config{}, fmt.Errorf("REDIS_URL is required")
	}
	return cfg, nil
}

func env(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
