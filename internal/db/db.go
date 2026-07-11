package db

import (
	"database/sql"
	"fmt"
	"net/url"
	"time"

	_ "github.com/lib/pq"
	"github.com/mrofisr/multitenant/internal/config"
)

// Connect establishes a connection to PostgreSQL and returns a *sql.DB handle.
// It verifies the connection before returning.
func Connect(cfg *config.Config) (*sql.DB, error) {
	// Reconstruct DSN from individual config values
	host := cfg.DBHost
	if host == "" {
		host = "127.0.0.1"
	}
	port := cfg.DBPort
	if port == "" {
		port = "5432"
	}
	user := cfg.DBUser
	password := cfg.DBPassword
	dbname := cfg.DBName

	// Construct connection string in URL format
	// postgres://user:password@host:port/dbname?sslmode=disable
	u := url.URL{
		Scheme: "postgres",
		Host:   fmt.Sprintf("%s:%s", host, port),
		Path:   dbname,
	}

	if user != "" || password != "" {
		if password != "" {
			u.User = url.UserPassword(user, password)
		} else {
			u.User = url.User(user)
		}
	}

	q := u.Query()
	q.Set("sslmode", "disable") // Ensure disable for local dev
	u.RawQuery = q.Encode()

	dsn := u.String()

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	// Set connection pool defaults
	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)

	// Verify connection
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	return db, nil
}
