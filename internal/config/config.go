// Package config loads application configuration from environment
// variables. Environment variables are the only supported source: in
// production they are injected by docker-compose; in local development
// they are exported manually (e.g. `export $(cat .env | xargs)`).
package config

import "os"

// Config holds all runtime configuration for the API service.
type Config struct {
	DBHost     string
	DBPort     string
	DBUser     string
	DBPassword string
	DBName     string
	APIKey     string
	ListenAddr string
}

const defaultListenAddr = ":8090"

// Load reads configuration from environment variables, applying documented
// defaults where a variable is unset. It does not validate required fields
// (e.g. APIKey) - callers are responsible for enforcing fail-closed checks.
func Load() Config {
	return Config{
		DBHost:     os.Getenv("DB_HOST"),
		DBPort:     os.Getenv("DB_PORT"),
		DBUser:     os.Getenv("DB_USER"),
		DBPassword: os.Getenv("DB_PASSWORD"),
		DBName:     os.Getenv("DB_NAME"),
		APIKey:     os.Getenv("API_KEY"),
		ListenAddr: getEnvOrDefault("LISTEN_ADDR", defaultListenAddr),
	}
}

func getEnvOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
