package handlers

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/mrofisr/multitenant/internal/repository"
)

// mockDomainRepo implements the domain repository interface for testing.
type mockDomainRepo struct {
	domains map[string]*repository.Domain
}

func newMockDomainRepo() *mockDomainRepo {
	return &mockDomainRepo{
		domains: make(map[string]*repository.Domain),
	}
}

func (m *mockDomainRepo) FindDomainByHost(ctx context.Context, host string) (*repository.Domain, error) {
	if domain, ok := m.domains[host]; ok {
		return domain, nil
	}
	return nil, sql.ErrNoRows
}

func (m *mockDomainRepo) addDomain(host string, domain *repository.Domain) {
	m.domains[host] = domain
}

// mockResourceRepo implements the resource repository interface for testing.
type mockResourceRepo struct {
	resources map[string]*repository.Resource
}

func newMockResourceRepo() *mockResourceRepo {
	return &mockResourceRepo{
		resources: make(map[string]*repository.Resource),
	}
}

func (m *mockResourceRepo) FindResourceByDomainID(ctx context.Context, domainID string) (*repository.Resource, error) {
	if resource, ok := m.resources[domainID]; ok {
		return resource, nil
	}
	return nil, sql.ErrNoRows
}

func (m *mockResourceRepo) addResource(domainID string, resource *repository.Resource) {
	m.resources[domainID] = resource
}

type closeNotifyingRecorder struct {
	*httptest.ResponseRecorder
	closed chan bool
}

func newCloseNotifyingRecorder() *closeNotifyingRecorder {
	return &closeNotifyingRecorder{
		ResponseRecorder: httptest.NewRecorder(),
		closed:           make(chan bool, 1),
	}
}

func (c *closeNotifyingRecorder) CloseNotify() <-chan bool {
	return c.closed
}

func TestTLSAskHandler(t *testing.T) {
	domainRepo := newMockDomainRepo()
	domainRepo.addDomain("registered.labs.jawara.cloud", &repository.Domain{
		ID:       "domain-1",
		TenantID: "tenant-1",
		Domain:   "registered.labs.jawara.cloud",
	})

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/api/v1/tls-ask", TLSAskHandler(domainRepo))

	tests := []struct {
		name       string
		domain     string
		wantStatus int
	}{
		{"admin domain always allowed", "labs.jawara.cloud", http.StatusOK},
		{"registered tenant domain allowed", "registered.labs.jawara.cloud", http.StatusOK},
		{"unregistered domain denied", "attacker.labs.jawara.cloud", http.StatusNotFound},
		{"missing domain param", "", http.StatusBadRequest},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/v1/tls-ask?domain="+tt.domain, nil)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)

			if w.Code != tt.wantStatus {
				t.Errorf("expected status %d, got %d", tt.wantStatus, w.Code)
			}
		})
	}
}

func TestProxyHandler_HappyPath(t *testing.T) {
	// Create a fake backend server
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, "backend response")
	}))
	defer backend.Close()

	// Parse backend URL to extract host and port
	u, err := url.Parse(backend.URL)
	if err != nil {
		t.Fatalf("failed to parse backend URL: %v", err)
	}
	backendHost := u.Hostname()
	backendPort, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatalf("failed to parse backend port: %v", err)
	}

	// Set up mock repositories
	domainRepo := newMockDomainRepo()
	resourceRepo := newMockResourceRepo()

	testDomainID := "test-domain-id"
	testHost := "test.labs.jawara.cloud"

	domainRepo.addDomain(testHost, &repository.Domain{
		ID:       testDomainID,
		TenantID: "tenant-1",
		Domain:   testHost,
		IsActive: true,
	})

	resourceRepo.addResource(testDomainID, &repository.Resource{
		ID:         "resource-1",
		TenantID:   "tenant-1",
		DomainID:   testDomainID,
		Host:       backendHost,
		Port:       backendPort,
		PathPrefix: "/",
	})

	// Create Gin test context
	gin.SetMode(gin.TestMode)
	w := newCloseNotifyingRecorder()
	c, _ := gin.CreateTestContext(w)

	// Create test request with matching Host header
	req := httptest.NewRequest(http.MethodGet, "/test-path", nil)
	req.Host = testHost
	c.Request = req

	// Execute handler
	handler := ProxyHandler(domainRepo, resourceRepo)
	handler(c)

	// Assert response
	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}

	if w.Body.String() != "backend response" {
		t.Errorf("expected body 'backend response', got '%s'", w.Body.String())
	}
}

func TestProxyHandler_UnknownDomain(t *testing.T) {
	// Set up empty mock repositories
	domainRepo := newMockDomainRepo()
	resourceRepo := newMockResourceRepo()

	// Create Gin test context
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	// Create test request with unregistered Host
	req := httptest.NewRequest(http.MethodGet, "/test-path", nil)
	req.Host = "unknown.labs.jawara.cloud"
	c.Request = req

	// Execute handler
	handler := ProxyHandler(domainRepo, resourceRepo)
	handler(c)

	// Assert 404 response
	if w.Code != http.StatusNotFound {
		t.Errorf("expected status 404, got %d", w.Code)
	}

	expectedBody := `{"error":"unknown domain"}`
	if w.Body.String() != expectedBody {
		t.Errorf("expected body '%s', got '%s'", expectedBody, w.Body.String())
	}
}

func TestProxyHandler_DomainWithoutResource(t *testing.T) {
	// Domain IS registered, but no resource has been mapped to it yet.
	domainRepo := newMockDomainRepo()
	resourceRepo := newMockResourceRepo()

	testHost := "unprovisioned.labs.jawara.cloud"
	domainRepo.addDomain(testHost, &repository.Domain{
		ID:       "domain-no-resource",
		TenantID: "tenant-1",
		Domain:   testHost,
		IsActive: true,
	})
	// Deliberately NOT calling resourceRepo.addResource(...)

	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Host = testHost
	c.Request = req

	handler := ProxyHandler(domainRepo, resourceRepo)
	handler(c)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d. Body: %s", w.Code, w.Body.String())
	}

	if !strings.Contains(w.Body.String(), `"status":"provisioned"`) {
		t.Errorf("expected placeholder provisioned response, got: %s", w.Body.String())
	}
	if !strings.Contains(w.Body.String(), testHost) {
		t.Errorf("expected response to echo the domain, got: %s", w.Body.String())
	}
}

func TestProxyHandler_AdminPassthrough(t *testing.T) {
	// Set up mock repositories (not used in this test)
	domainRepo := newMockDomainRepo()
	resourceRepo := newMockResourceRepo()

	// Create Gin test context with a handler chain
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	r := gin.New()

	// Track if the next handler was called
	nextCalled := false
	r.Use(ProxyHandler(domainRepo, resourceRepo))
	r.GET("/api/v1/tenants", func(c *gin.Context) {
		nextCalled = true
		c.String(http.StatusOK, "admin handler reached")
	})

	// Create test request with admin Host
	req := httptest.NewRequest(http.MethodGet, "/api/v1/tenants", nil)
	req.Host = "labs.jawara.cloud"

	// Execute request
	r.ServeHTTP(w, req)

	// Assert that the next handler was called (admin passthrough)
	if !nextCalled {
		t.Error("expected next handler to be called for admin host")
	}

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}
}

func TestProxyHandler_HostWithPort(t *testing.T) {
	// Create a fake backend server
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, "backend response")
	}))
	defer backend.Close()

	// Parse backend URL
	u, err := url.Parse(backend.URL)
	if err != nil {
		t.Fatalf("failed to parse backend URL: %v", err)
	}
	backendHost := u.Hostname()
	backendPort, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatalf("failed to parse backend port: %v", err)
	}

	// Set up mock repositories
	domainRepo := newMockDomainRepo()
	resourceRepo := newMockResourceRepo()

	testDomainID := "test-domain-id"
	testHost := "test.labs.jawara.cloud"

	domainRepo.addDomain(testHost, &repository.Domain{
		ID:       testDomainID,
		TenantID: "tenant-1",
		Domain:   testHost,
		IsActive: true,
	})

	resourceRepo.addResource(testDomainID, &repository.Resource{
		ID:         "resource-1",
		TenantID:   "tenant-1",
		DomainID:   testDomainID,
		Host:       backendHost,
		Port:       backendPort,
		PathPrefix: "/",
	})

	// Create Gin test context
	gin.SetMode(gin.TestMode)
	w := newCloseNotifyingRecorder()
	c, _ := gin.CreateTestContext(w)

	// Create test request with Host including port
	req := httptest.NewRequest(http.MethodGet, "/test-path", nil)
	req.Host = testHost + ":8090" // Include port in Host header
	c.Request = req

	// Execute handler
	handler := ProxyHandler(domainRepo, resourceRepo)
	handler(c)

	// Assert response
	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}

	if w.Body.String() != "backend response" {
		t.Errorf("expected body 'backend response', got '%s'", w.Body.String())
	}
}

func TestProxyHandler_PathPrefixRewriting(t *testing.T) {
	// Create a fake backend server that echoes the request path
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		fmt.Fprintf(w, "path=%s", r.URL.Path)
	}))
	defer backend.Close()

	// Parse backend URL
	u, err := url.Parse(backend.URL)
	if err != nil {
		t.Fatalf("failed to parse backend URL: %v", err)
	}
	backendHost := u.Hostname()
	backendPort, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatalf("failed to parse backend port: %v", err)
	}

	// Set up mock repositories
	domainRepo := newMockDomainRepo()
	resourceRepo := newMockResourceRepo()

	testDomainID := "test-domain-id"
	testHost := "test.labs.jawara.cloud"

	domainRepo.addDomain(testHost, &repository.Domain{
		ID:       testDomainID,
		TenantID: "tenant-1",
		Domain:   testHost,
		IsActive: true,
	})

	resourceRepo.addResource(testDomainID, &repository.Resource{
		ID:         "resource-1",
		TenantID:   "tenant-1",
		DomainID:   testDomainID,
		Host:       backendHost,
		Port:       backendPort,
		PathPrefix: "/api/v1",
	})

	// Create Gin test context
	gin.SetMode(gin.TestMode)
	w := newCloseNotifyingRecorder()
	c, _ := gin.CreateTestContext(w)

	// Create test request with path that should be stripped
	req := httptest.NewRequest(http.MethodGet, "/api/v1/users", nil)
	req.Host = testHost
	c.Request = req

	// Execute handler
	handler := ProxyHandler(domainRepo, resourceRepo)
	handler(c)

	// Assert response - path prefix should be stripped
	if w.Code != http.StatusOK {
		t.Errorf("expected status 200, got %d", w.Code)
	}

	expectedBody := "path=/users"
	if w.Body.String() != expectedBody {
		t.Errorf("expected body '%s', got '%s'", expectedBody, w.Body.String())
	}
}
