package config

import (
	"os"
	"strings"
)

// Config holds runtime configuration loaded from environment variables.
type Config struct {
	Port          string
	DBDriver      string // "sqlite" or "postgres"
	DatabaseURL   string
	BlobBackend   string // "local"
	LocalDataDir  string
	PublicBaseURL string
	EnableGeocode bool
}

// Load reads environment variables with laptop-friendly defaults.
func Load() Config {
	return Config{
		Port:          getEnv("PORT", "8080"),
		DBDriver:      strings.ToLower(getEnv("DB_DRIVER", "sqlite")),
		DatabaseURL:   getEnv("DATABASE_URL", "./data/cartodeck.db"),
		BlobBackend:   strings.ToLower(getEnv("BLOB_BACKEND", "local")),
		LocalDataDir:  getEnv("LOCAL_DATA_DIR", "./data/media"),
		PublicBaseURL: strings.TrimRight(getEnv("PUBLIC_BASE_URL", "http://localhost:8080"), "/"),
		EnableGeocode: getEnv("ENABLE_GEOCODE", "true") == "true",
	}
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
