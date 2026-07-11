package handlers

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/mrofisr/multitenant/internal/repository"
)

// DomainFinder defines the interface for looking up domains by host.
type DomainFinder interface {
	FindDomainByHost(ctx context.Context, host string) (*repository.Domain, error)
}

// ResourceFinder defines the interface for looking up resources by domain ID.
type ResourceFinder interface {
	FindResourceByDomainID(ctx context.Context, domainID string) (*repository.Resource, error)
}

// TLSAskHandler returns a gin.HandlerFunc for Caddy's On-Demand TLS "ask" endpoint.
// It verifies if a domain is permitted to receive a TLS certificate.
func TLSAskHandler(domainRepo DomainFinder) gin.HandlerFunc {
	return func(c *gin.Context) {
		domain := c.Query("domain")
		if domain == "" {
			c.AbortWithStatus(http.StatusBadRequest)
			return
		}

		// Admin domain is always permitted
		if domain == "labs.jawara.cloud" {
			c.Status(http.StatusOK)
			return
		}

		// For tenant domains, verify they exist in our database
		ctx := c.Request.Context()
		_, err := domainRepo.FindDomainByHost(ctx, domain)
		if err != nil {
			if err == sql.ErrNoRows {
				c.AbortWithStatus(http.StatusNotFound)
				return
			}
			log.Printf("TLS ask endpoint error looking up domain %s: %v", domain, err)
			c.AbortWithStatus(http.StatusInternalServerError)
			return
		}

		// Domain exists, allow Caddy to issue cert
		c.Status(http.StatusOK)
	}
}

// ProxyHandler returns a gin.HandlerFunc that performs Host-based reverse proxy routing.
// It extracts the Host header, looks up the domain and resource in the database,
// and proxies the request to the configured backend.
//
// Admin traffic (labs.jawara.cloud) is passed through via c.Next() to allow
// admin route handlers to take over.
func ProxyHandler(domainRepo DomainFinder, resourceRepo ResourceFinder) gin.HandlerFunc {
	return func(c *gin.Context) {
		// Extract host from request, strip port if present
		host := c.Request.Host
		if idx := strings.Index(host, ":"); idx != -1 {
			host = host[:idx]
		}

		// Admin route passthrough: if host matches admin domain (or local IPs for health checks), let it fall through
		if host == "labs.jawara.cloud" || host == "127.0.0.1" || host == "localhost" {
			c.Next()
			return
		}

		ctx := c.Request.Context()

		// Look up domain by host
		domain, err := domainRepo.FindDomainByHost(ctx, host)
		if err != nil {
			if err == sql.ErrNoRows {
				c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "unknown domain"})
				return
			}
			log.Printf("error finding domain by host %s: %v", host, err)
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
			return
		}

		// Look up resource by domain ID
		resource, err := resourceRepo.FindResourceByDomainID(ctx, domain.ID)
		if err != nil {
			if err == sql.ErrNoRows {
				// Domain is registered but has no backend resource mapped yet.
				// Serve a default placeholder response instead of a 404, so a
				// freshly created domain is immediately reachable (PoC-level
				// "auto-provisioning": no real backend is spawned, just a stub).
				c.AbortWithStatusJSON(http.StatusOK, gin.H{
					"status":  "provisioned",
					"domain":  host,
					"message": "This domain is registered but has no backend resource configured yet.",
				})
				return
			}
			log.Printf("error finding resource for domain %s: %v", domain.ID, err)
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
			return
		}

		// Build target URL
		targetURL := &url.URL{
			Scheme: "http",
			Host:   resource.Host + ":" + strconv.Itoa(resource.Port),
		}

		// Create reverse proxy
		proxy := httputil.NewSingleHostReverseProxy(targetURL)

		// Preserve original Host header and handle path prefix rewriting
		originalDirector := proxy.Director
		proxy.Director = func(req *http.Request) {
			originalDirector(req)

			// Preserve the original Host header for backends that check it
			req.Host = host

			// Handle path prefix rewriting if configured
			if resource.PathPrefix != "/" && resource.PathPrefix != "" {
				// Strip the path prefix from the request path before forwarding
				if strings.HasPrefix(req.URL.Path, resource.PathPrefix) {
					req.URL.Path = strings.TrimPrefix(req.URL.Path, resource.PathPrefix)
					if req.URL.Path == "" {
						req.URL.Path = "/"
					}
				}
			}
		}

		// Log proxy errors instead of swallowing them
		proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
			log.Printf("proxy error for host %s to %s: %v", host, targetURL.String(), err)
			http.Error(w, "bad gateway", http.StatusBadGateway)
		}

		// Serve the proxied request
		proxy.ServeHTTP(c.Writer, c.Request)
	}
}
