package middleware

import (
	"crypto/subtle"
	"net/http"

	"github.com/gin-gonic/gin"
)

// APIKeyAuth returns a Gin middleware handler that validates the X-API-Key header
// against the expected API key using constant-time comparison to prevent timing attacks.
//
// If the key is missing or incorrect, the request is aborted with a 401 Unauthorized response.
// This middleware should be applied only to admin/management routes, not to tenant-facing routes.
func APIKeyAuth(expectedKey string) gin.HandlerFunc {
	return func(c *gin.Context) {
		providedKey := c.GetHeader("X-API-Key")

		// If no key provided, abort immediately
		if providedKey == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}

		// Use constant-time comparison to prevent timing attacks
		// subtle.ConstantTimeCompare returns 1 if equal, 0 otherwise
		if subtle.ConstantTimeCompare([]byte(providedKey), []byte(expectedKey)) != 1 {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}

		// Key is valid, proceed to next handler
		c.Next()
	}
}
