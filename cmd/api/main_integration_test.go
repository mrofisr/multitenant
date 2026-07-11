package main

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	_ "github.com/lib/pq"
	"github.com/mrofisr/multitenant/internal/config"
	"github.com/mrofisr/multitenant/internal/db"
	"github.com/mrofisr/multitenant/internal/repository"
)

// closeNotifyingRecorder wraps httptest.ResponseRecorder to satisfy http.CloseNotifier,
// which Gin's responseWriter unconditionally requires when httputil.ReverseProxy
// checks for it. Without this, ReverseProxy.ServeHTTP panics with a type-assertion
// failure against a bare httptest.ResponseRecorder. Mirrors the same fix already
// applied in internal/handlers/proxy_test.go.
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

func setupTestDB(t *testing.T) (*sql.DB, string) {
	t.Helper()

	// Create unique container name for this test run
	containerName := fmt.Sprintf("pg-integration-test-%d", time.Now().UnixNano())

	// Start Postgres container
	cmd := exec.Command("docker", "run", "-d", "--name", containerName,
		"-e", "POSTGRES_USER=testuser",
		"-e", "POSTGRES_PASSWORD=testpass",
		"-e", "POSTGRES_DB=testdb",
		"-p", "5432", // Let docker map a random high port
		"postgres:16-alpine",
	)
	if err := cmd.Run(); err != nil {
		t.Fatalf("failed to start postgres container: %v", err)
	}

	// Ensure cleanup on test completion
	t.Cleanup(func() {
		exec.Command("docker", "rm", "-f", containerName).Run()
	})

	// Get mapped port
	portCmd := exec.Command("docker", "port", containerName, "5432/tcp")
	out, err := portCmd.Output()
	if err != nil {
		t.Fatalf("failed to get mapped port: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	parts := strings.Split(lines[0], ":")
	if len(parts) < 2 {
		t.Fatalf("unexpected port format: %s", string(out))
	}
	port := parts[len(parts)-1]

	// Wait for DB to be ready (up to 10 seconds)
	cfg := &config.Config{
		DBHost:     "127.0.0.1",
		DBPort:     port,
		DBUser:     "testuser",
		DBPassword: "testpass",
		DBName:     "testdb",
	}

	var testDB *sql.DB
	for i := 0; i < 10; i++ {
		testDB, err = db.Connect(cfg)
		if err == nil {
			break
		}
		time.Sleep(1 * time.Second)
	}
	if err != nil {
		t.Fatalf("database did not become ready: %v", err)
	}

	// Apply migrations
	migrationsDir := filepath.Join("..", "..", "migrations")
	files, err := os.ReadDir(migrationsDir)
	if err != nil {
		t.Fatalf("failed to read migrations directory: %v", err)
	}

	for _, f := range files {
		if strings.HasSuffix(f.Name(), ".up.sql") {
			content, err := os.ReadFile(filepath.Join(migrationsDir, f.Name()))
			if err != nil {
				t.Fatalf("failed to read migration %s: %v", f.Name(), err)
			}
			if _, err := testDB.Exec(string(content)); err != nil {
				t.Fatalf("failed to apply migration %s: %v", f.Name(), err)
			}
		}
	}

	return testDB, port
}

// TestProxyHandler_IntegrationGap demonstrates the integration gap:
// ProxyHandler exists and is unit-tested, but is NOT wired into the router.
// This test FAILS BEFORE the fix (request to tenant domain gets Gin's 404),
// and PASSES AFTER the fix (request is proxied to backend).
func TestProxyHandler_IntegrationGap(t *testing.T) {
	// Setup test database
	testDB, _ := setupTestDB(t)
	defer testDB.Close()

	ctx := context.Background()

	// Create test tenant, domain, and resource
	tenantRepo := repository.NewTenantRepo(testDB)
	domainRepo := repository.NewDomainRepo(testDB)
	resourceRepo := repository.NewResourceRepo(testDB)

	tenant, err := tenantRepo.CreateTenant(ctx, "Test Tenant")
	if err != nil {
		t.Fatalf("failed to create tenant: %v", err)
	}

	domain, err := domainRepo.CreateDomain(ctx, tenant.ID, "tenant1.labs.jawara.cloud")
	if err != nil {
		t.Fatalf("failed to create domain: %v", err)
	}

	// Create a fake backend server
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("backend response from tenant1"))
	}))
	defer backend.Close()

	// Parse backend URL to get real host and port
	backendURL, err := url.Parse(backend.URL)
	if err != nil {
		t.Fatalf("failed to parse backend URL: %v", err)
	}
	backendHost := backendURL.Hostname()
	backendPort, err := strconv.Atoi(backendURL.Port())
	if err != nil {
		t.Fatalf("failed to parse backend port: %v", err)
	}

	_, err = resourceRepo.CreateResource(ctx, tenant.ID, domain.ID, backendHost, backendPort, "/")
	if err != nil {
		t.Fatalf("failed to create resource: %v", err)
	}

	// Build the router EXACTLY as main.go does (via SetupRouter)
	gin.SetMode(gin.TestMode)
	cfg := &config.Config{
		APIKey:     "test-api-key",
		ListenAddr: ":8090",
	}
	router := SetupRouter(cfg, testDB)

	// Create test request with tenant domain as Host
	req := httptest.NewRequest(http.MethodGet, "/some-path", nil)
	req.Host = "tenant1.labs.jawara.cloud"
	w := newCloseNotifyingRecorder()

	// Execute request through full router
	router.ServeHTTP(w, req)

	// Verify that request is successfully proxied
	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200 (proxied), got %d. Body: %s", w.Code, w.Body.String())
	}

	body := w.Body.String()
	if !strings.Contains(body, "backend response from tenant1") {
		t.Fatalf("expected proxy response from backend, got: %s", body)
	}

	t.Logf("✓ Request successfully proxied to backend via ProxyHandler")

	// Test 2: Unregistered domain should get 404 from ProxyHandler (not Gin's 404)
	req2 := httptest.NewRequest(http.MethodGet, "/some-path", nil)
	req2.Host = "unknown.labs.jawara.cloud"
	w2 := newCloseNotifyingRecorder()

	router.ServeHTTP(w2, req2)

	if w2.Code != http.StatusNotFound {
		t.Errorf("expected status 404 for unknown domain, got %d", w2.Code)
	}

	body2 := w2.Body.String()
	if !strings.Contains(body2, "unknown domain") || strings.Contains(body2, "404 page not found") {
		t.Errorf("expected ProxyHandler 404 JSON, got Gin's generic 404: %s", body2)
	}

	t.Logf("✓ Unregistered domain correctly handled by ProxyHandler")
}

// TestAdminRoutes_Passthrough verifies that admin routes (Host == "labs.jawara.cloud")
// continue to work correctly. This test should PASS both before and after the fix.
func TestAdminRoutes_Passthrough(t *testing.T) {
	testDB, _ := setupTestDB(t)
	defer testDB.Close()

	gin.SetMode(gin.TestMode)
	cfg := &config.Config{
		APIKey:     "test-api-key",
		ListenAddr: ":8090",
	}
	router := SetupRouter(cfg, testDB)

	// Test /status endpoint
	req := httptest.NewRequest(http.MethodGet, "/status", nil)
	req.Host = "labs.jawara.cloud"
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200 for /status, got %d", w.Code)
	}

	// Test /api/v1/health endpoint
	req = httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	req.Host = "labs.jawara.cloud"
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected status 200 for /api/v1/health, got %d", w.Code)
	}

	t.Logf("✓ Admin routes work correctly with Host=labs.jawara.cloud")
}
