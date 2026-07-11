package main

import (
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"os"

	"github.com/gin-gonic/gin"
	"github.com/mrofisr/multitenant/internal/config"
	"github.com/mrofisr/multitenant/internal/db"
	"github.com/mrofisr/multitenant/internal/handlers"
	"github.com/mrofisr/multitenant/internal/handlers/admin"
	"github.com/mrofisr/multitenant/internal/middleware"
	"github.com/mrofisr/multitenant/internal/repository"
)

func SetupRouter(cfg *config.Config, database *sql.DB) *gin.Engine {
	tenantRepo := repository.NewTenantRepo(database)
	domainRepo := repository.NewDomainRepo(database)
	resourceRepo := repository.NewResourceRepo(database)

	r := gin.New()
	r.Use(gin.Recovery())

	// CRITICAL: ProxyHandler MUST be registered as global middleware BEFORE all routes.
	// It intercepts tenant domain traffic (Host != "labs.jawara.cloud") and proxies to backends.
	// Admin traffic (Host == "labs.jawara.cloud") falls through via c.Next() to reach admin routes.
	r.Use(handlers.ProxyHandler(domainRepo, resourceRepo))

	// Simple status check endpoint.
	r.GET("/status", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	// Health check endpoint (unauthenticated)
	r.GET("/api/v1/health", handlers.HealthHandler(database))

	// Caddy On-Demand TLS Ask endpoint (unauthenticated, internal to localhost)
	r.GET("/api/v1/tls-ask", handlers.TLSAskHandler(domainRepo))

	// Admin API routes (authenticated)
	v1 := r.Group("/api/v1")
	v1.Use(middleware.APIKeyAuth(cfg.APIKey))
	{
		// Tenant management
		v1.POST("/tenants", admin.CreateTenant(tenantRepo))
		v1.GET("/tenants", admin.ListTenants(tenantRepo))
		v1.GET("/tenants/:id", admin.GetTenant(tenantRepo))

		// Domain management (scoped to tenant)
		v1.POST("/tenants/:id/domains", admin.CreateDomain(domainRepo))
		v1.GET("/tenants/:id/domains", admin.ListTenantDomains(domainRepo))
		v1.DELETE("/domains/:id", admin.DeleteDomain(domainRepo))

		// Resource management (scoped to domain)
		v1.POST("/domains/:id/resources", admin.CreateResource(domainRepo, resourceRepo))
		v1.GET("/domains/:id/resources", admin.ListDomainResources(resourceRepo))
	}

	return r
}

func main() {
	cfg := config.Load()

	// Fail-closed security requirement: APIKey must not be empty.
	if cfg.APIKey == "" {
		fmt.Fprintln(os.Stderr, "error: API_KEY environment variable is not set")
		os.Exit(1)
	}

	// Initialize database connection
	database, err := db.Connect(&cfg)
	if err != nil {
		log.Fatalf("failed to connect to database: %v", err)
	}
	defer database.Close()

	// Set Gin to release mode if not in debug.
	gin.SetMode(gin.ReleaseMode)

	r := SetupRouter(&cfg, database)

	// Log "listening on <addr>" once started.
	log.Printf("listening on %s", cfg.ListenAddr)

	if err := r.Run(cfg.ListenAddr); err != nil {
		log.Fatalf("failed to start server: %v", err)
	}
}
