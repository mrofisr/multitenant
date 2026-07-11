//go:build e2e

package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"
)

const (
	apiBaseURL = "http://127.0.0.1:8090"
	apiKey     = "changeme" // Must match .env API_KEY
)

type CreateTenantRequest struct {
	Name string `json:"name"`
}

type Tenant struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	IsActive  bool      `json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
}

type CreateDomainRequest struct {
	Domain string `json:"domain"`
}

type Domain struct {
	ID        string    `json:"id"`
	TenantID  string    `json:"tenant_id"`
	Domain    string    `json:"domain"`
	IsActive  bool      `json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
}

type CreateResourceRequest struct {
	Host       string `json:"host"`
	Port       int    `json:"port"`
	PathPrefix string `json:"path_prefix"`
}

type Resource struct {
	ID         string    `json:"id"`
	TenantID   string    `json:"tenant_id"`
	DomainID   string    `json:"domain_id"`
	Host       string    `json:"host"`
	Port       int       `json:"port"`
	PathPrefix string    `json:"path_prefix"`
	CreatedAt  time.Time `json:"created_at"`
}

// TestProxyE2E tests end-to-end proxy routing over real HTTP network calls.
// Requires: docker compose --profile e2e up -d (postgres + api + test-backend running)
//
// Flow:
// 1. We use the test-backend container (nginx) as the resource target
// 2. Create tenant via API
// 3. Create domain via API
// 4. Create resource pointing to test-backend container
// 5. Send HTTP request with Host header matching the domain
// 6. Verify response is proxied from the test-backend
func TestProxyE2E(t *testing.T) {
	backendResponse := "e2e-test-backend-response\n" // Nginx adds a newline to text files

	// 1. Create tenant
	tenantName := fmt.Sprintf("E2E Test Tenant %d", time.Now().UnixNano())
	tenant := createTenant(t, tenantName)
	t.Logf("✓ Created tenant: %s (ID: %s)", tenant.Name, tenant.ID)

	// 2. Create domain
	testDomain := fmt.Sprintf("e2e-test-%d.labs.jawara.cloud", time.Now().UnixNano())
	domain := createDomain(t, tenant.ID, testDomain)
	t.Logf("✓ Created domain: %s (ID: %s)", domain.Domain, domain.ID)

	// 3. Create resource pointing to test-backend container
	resource := createResource(t, domain.ID, "test-backend", 80, "/")
	t.Logf("✓ Created resource: %s:%d%s (ID: %s)", resource.Host, resource.Port, resource.PathPrefix, resource.ID)

	// 4. Send request with Host header to proxy endpoint
	client := &http.Client{Timeout: 5 * time.Second}
	req, err := http.NewRequest(http.MethodGet, apiBaseURL+"/", nil)
	if err != nil {
		t.Fatalf("failed to create request: %v", err)
	}
	req.Host = testDomain

	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("failed to send request: %v", err)
	}
	defer resp.Body.Close()

	// 5. Verify response
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected status 200, got %d", resp.StatusCode)
	}

	buf := new(bytes.Buffer)
	buf.ReadFrom(resp.Body)
	body := buf.String()

	if body != backendResponse {
		t.Fatalf("expected body %q, got %q", backendResponse, body)
	}

	t.Logf("✓ Request successfully proxied to backend")
	t.Logf("✓ Response body matches: %q", body)
}

// TestProxyE2E_UnregisteredDomain tests that unregistered Host headers return 404
func TestProxyE2E_UnregisteredDomain(t *testing.T) {
	client := &http.Client{Timeout: 5 * time.Second}
	req, err := http.NewRequest(http.MethodGet, apiBaseURL+"/test-path", nil)
	if err != nil {
		t.Fatalf("failed to create request: %v", err)
	}
	req.Host = "unregistered-e2e-test.labs.jawara.cloud"

	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("failed to send request: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected status 404, got %d", resp.StatusCode)
	}

	buf := new(bytes.Buffer)
	buf.ReadFrom(resp.Body)
	body := buf.String()

	if !bytes.Contains(buf.Bytes(), []byte("unknown domain")) {
		t.Fatalf("expected error message containing 'unknown domain', got: %s", body)
	}

	t.Logf("✓ Unregistered domain correctly returned 404")
	t.Logf("✓ Error message: %s", body)
}

// Helper functions

func createTenant(t *testing.T, name string) *Tenant {
	t.Helper()

	reqBody := CreateTenantRequest{Name: name}
	jsonData, _ := json.Marshal(reqBody)

	req, err := http.NewRequest(http.MethodPost, apiBaseURL+"/api/v1/tenants", bytes.NewBuffer(jsonData))
	if err != nil {
		t.Fatalf("failed to create tenant request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", apiKey)
	req.Host = "labs.jawara.cloud" // Admin API requires labs.jawara.cloud Host header

	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("failed to create tenant: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		buf := new(bytes.Buffer)
		buf.ReadFrom(resp.Body)
		t.Fatalf("expected status 201, got %d. Body: %s", resp.StatusCode, buf.String())
	}

	var tenant Tenant
	if err := json.NewDecoder(resp.Body).Decode(&tenant); err != nil {
		t.Fatalf("failed to decode tenant response: %v", err)
	}

	return &tenant
}

func createDomain(t *testing.T, tenantID, domain string) *Domain {
	t.Helper()

	reqBody := CreateDomainRequest{Domain: domain}
	jsonData, _ := json.Marshal(reqBody)

	url := fmt.Sprintf("%s/api/v1/tenants/%s/domains", apiBaseURL, tenantID)
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewBuffer(jsonData))
	if err != nil {
		t.Fatalf("failed to create domain request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", apiKey)
	req.Host = "labs.jawara.cloud" // Admin API requires labs.jawara.cloud Host header

	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("failed to create domain: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		buf := new(bytes.Buffer)
		buf.ReadFrom(resp.Body)
		t.Fatalf("expected status 201, got %d. Body: %s", resp.StatusCode, buf.String())
	}

	var d Domain
	if err := json.NewDecoder(resp.Body).Decode(&d); err != nil {
		t.Fatalf("failed to decode domain response: %v", err)
	}

	return &d
}

func createResource(t *testing.T, domainID, host string, port int, pathPrefix string) *Resource {
	t.Helper()

	reqBody := CreateResourceRequest{
		Host:       host,
		Port:       port,
		PathPrefix: pathPrefix,
	}
	jsonData, _ := json.Marshal(reqBody)

	url := fmt.Sprintf("%s/api/v1/domains/%s/resources", apiBaseURL, domainID)
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewBuffer(jsonData))
	if err != nil {
		t.Fatalf("failed to create resource request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", apiKey)
	req.Host = "labs.jawara.cloud" // Admin API requires labs.jawara.cloud Host header

	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("failed to create resource: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		buf := new(bytes.Buffer)
		buf.ReadFrom(resp.Body)
		t.Fatalf("expected status 201, got %d. Body: %s", resp.StatusCode, buf.String())
	}

	var r Resource
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		t.Fatalf("failed to decode resource response: %v", err)
	}

	return &r
}
