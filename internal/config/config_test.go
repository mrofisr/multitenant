package config_test

import (
	"os"
	"testing"

	"github.com/mrofisr/multitenant/internal/config"
)

func TestLoad_Defaults(t *testing.T) {
	// Clear any existing env vars that might interfere
	os.Clearenv()

	cfg := config.Load()

	if cfg.ListenAddr != ":8090" {
		t.Errorf("expected ListenAddr to default to :8090, got %q", cfg.ListenAddr)
	}
	if cfg.APIKey != "" {
		t.Errorf("expected APIKey to be empty, got %q", cfg.APIKey)
	}
	// Other string fields should be empty ("") and int fields 0 by default.
	if cfg.DBHost != "" || cfg.DBPort != "" || cfg.DBUser != "" || cfg.DBPassword != "" || cfg.DBName != "" {
		t.Errorf("expected DB fields to be empty zero-values by default, got %+v", cfg)
	}
}

func TestLoad_WithEnvVars(t *testing.T) {
	os.Clearenv()

	t.Setenv("API_KEY", "test-secret-key")
	t.Setenv("LISTEN_ADDR", ":9000")
	t.Setenv("DB_HOST", "localhost")
	t.Setenv("DB_PORT", "5432")
	t.Setenv("DB_USER", "postgres")
	t.Setenv("DB_PASSWORD", "secret")
	t.Setenv("DB_NAME", "mydb")

	cfg := config.Load()

	if cfg.APIKey != "test-secret-key" {
		t.Errorf("expected APIKey to be 'test-secret-key', got %q", cfg.APIKey)
	}
	if cfg.ListenAddr != ":9000" {
		t.Errorf("expected ListenAddr to be ':9000', got %q", cfg.ListenAddr)
	}
	if cfg.DBHost != "localhost" {
		t.Errorf("expected DBHost to be 'localhost', got %q", cfg.DBHost)
	}
	if cfg.DBPort != "5432" {
		t.Errorf("expected DBPort to be '5432', got %q", cfg.DBPort)
	}
	if cfg.DBUser != "postgres" {
		t.Errorf("expected DBUser to be 'postgres', got %q", cfg.DBUser)
	}
	if cfg.DBPassword != "secret" {
		t.Errorf("expected DBPassword to be 'secret', got %q", cfg.DBPassword)
	}
	if cfg.DBName != "mydb" {
		t.Errorf("expected DBName to be 'mydb', got %q", cfg.DBName)
	}
}
