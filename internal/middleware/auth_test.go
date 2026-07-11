package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

func TestAPIKeyAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	expectedKey := "test-secret-key-12345"

	tests := []struct {
		name           string
		apiKey         string
		expectedStatus int
		handlerCalled  bool
	}{
		{
			name:           "valid API key",
			apiKey:         "test-secret-key-12345",
			expectedStatus: http.StatusOK,
			handlerCalled:  true,
		},
		{
			name:           "wrong API key",
			apiKey:         "wrong-key",
			expectedStatus: http.StatusUnauthorized,
			handlerCalled:  false,
		},
		{
			name:           "missing API key",
			apiKey:         "",
			expectedStatus: http.StatusUnauthorized,
			handlerCalled:  false,
		},
		{
			name:           "empty API key",
			apiKey:         "",
			expectedStatus: http.StatusUnauthorized,
			handlerCalled:  false,
		},
		{
			name:           "very long API key",
			apiKey:         strings.Repeat("a", 1000),
			expectedStatus: http.StatusUnauthorized,
			handlerCalled:  false,
		},
		{
			name:           "unicode in API key",
			apiKey:         "test-key-🔑",
			expectedStatus: http.StatusUnauthorized,
			handlerCalled:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Track if handler was called
			handlerCalled := false

			// Setup router with middleware and test handler
			router := gin.New()
			router.Use(APIKeyAuth(expectedKey))
			router.GET("/test", func(c *gin.Context) {
				handlerCalled = true
				c.JSON(http.StatusOK, gin.H{"message": "success"})
			})

			// Create request
			req := httptest.NewRequest("GET", "/test", nil)
			if tt.apiKey != "" {
				req.Header.Set("X-API-Key", tt.apiKey)
			}

			// Record response
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)

			// Assertions
			assert.Equal(t, tt.expectedStatus, w.Code, "Expected status code %d, got %d", tt.expectedStatus, w.Code)
			assert.Equal(t, tt.handlerCalled, handlerCalled, "Handler call expectation mismatch")

			// For unauthorized responses, check error message
			if tt.expectedStatus == http.StatusUnauthorized {
				assert.Contains(t, w.Body.String(), "unauthorized", "Response body should contain 'unauthorized'")
			}
		})
	}
}

func TestAPIKeyAuth_TimingSafety(t *testing.T) {
	gin.SetMode(gin.TestMode)
	expectedKey := "correct-key"

	// Test that different length keys don't reveal timing information
	// This is more of a behavioral test - the real protection is in crypto/subtle
	testKeys := []string{
		"short",
		"medium-length-key",
		"very-long-incorrect-key-that-should-not-match",
	}

	for _, key := range testKeys {
		t.Run("key_length_"+key, func(t *testing.T) {
			router := gin.New()
			router.Use(APIKeyAuth(expectedKey))
			router.GET("/test", func(c *gin.Context) {
				c.JSON(http.StatusOK, gin.H{"message": "success"})
			})

			req := httptest.NewRequest("GET", "/test", nil)
			req.Header.Set("X-API-Key", key)

			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)

			// All incorrect keys should return 401
			assert.Equal(t, http.StatusUnauthorized, w.Code)
			assert.Contains(t, w.Body.String(), "unauthorized")
		})
	}
}
