package repository_test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/mrofisr/multitenant/internal/config"
	"github.com/mrofisr/multitenant/internal/db"
	"github.com/mrofisr/multitenant/internal/repository"
)

func setupTestDB(t *testing.T) (*sql.DB, string) {
	t.Helper()

	// Create unique container name for this test run
	containerName := fmt.Sprintf("pg-test-%d", time.Now().UnixNano())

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
	// Output format example:
	// 0.0.0.0:32768
	// [::]:32768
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

func TestTenantIsolation(t *testing.T) {
	dbConn, _ := setupTestDB(t)
	defer dbConn.Close()

	ctx := context.Background()

	tenantRepo := repository.NewTenantRepo(dbConn)
	domainRepo := repository.NewDomainRepo(dbConn)
	resourceRepo := repository.NewResourceRepo(dbConn)

	// Create Tenant A
	tenantA, err := tenantRepo.CreateTenant(ctx, "Tenant A")
	if err != nil {
		t.Fatalf("failed to create Tenant A: %v", err)
	}

	// Create Domain A + Resource A
	domainA, err := domainRepo.CreateDomain(ctx, tenantA.ID, "a.example.com")
	if err != nil {
		t.Fatalf("failed to create Domain A: %v", err)
	}
	_, err = resourceRepo.CreateResource(ctx, tenantA.ID, domainA.ID, "10.0.0.1", 8080, "/")
	if err != nil {
		t.Fatalf("failed to create Resource A: %v", err)
	}

	// Create Tenant B
	tenantB, err := tenantRepo.CreateTenant(ctx, "Tenant B")
	if err != nil {
		t.Fatalf("failed to create Tenant B: %v", err)
	}

	// Create Domain B + Resource B
	domainB, err := domainRepo.CreateDomain(ctx, tenantB.ID, "b.example.com")
	if err != nil {
		t.Fatalf("failed to create Domain B: %v", err)
	}
	_, err = resourceRepo.CreateResource(ctx, tenantB.ID, domainB.ID, "10.0.0.2", 8080, "/")
	if err != nil {
		t.Fatalf("failed to create Resource B: %v", err)
	}

	// ISOLATION ASSERTION 1: ListTenantDomains
	// Tenant A should only see Domain A
	domainsA, err := domainRepo.ListTenantDomains(ctx, tenantA.ID)
	if err != nil {
		t.Fatalf("failed to list domains for Tenant A: %v", err)
	}
	if len(domainsA) != 1 {
		t.Errorf("expected 1 domain for Tenant A, got %d", len(domainsA))
	} else if domainsA[0].ID != domainA.ID {
		t.Errorf("expected Domain A ID %s, got %s", domainA.ID, domainsA[0].ID)
	}

	// Tenant B should only see Domain B
	domainsB, err := domainRepo.ListTenantDomains(ctx, tenantB.ID)
	if err != nil {
		t.Fatalf("failed to list domains for Tenant B: %v", err)
	}
	if len(domainsB) != 1 {
		t.Errorf("expected 1 domain for Tenant B, got %d", len(domainsB))
	} else if domainsB[0].ID != domainB.ID {
		t.Errorf("expected Domain B ID %s, got %s", domainB.ID, domainsB[0].ID)
	}

	// ISOLATION ASSERTION 2: GetTenantResource
	// Attempting to read Domain B's resource while scoped by Tenant A's ID MUST return zero rows.
	_, err = resourceRepo.GetTenantResource(ctx, tenantA.ID, domainB.ID)
	if err == nil {
		t.Fatalf("ISOLATION BREACH: Tenant A was able to read Domain B's resource!")
	}
	if !strings.Contains(err.Error(), "no rows") {
		t.Errorf("expected 'no rows' error when accessing cross-tenant resource, got: %v", err)
	}

	// Check error handling for malformed UUID
	_, err = domainRepo.ListTenantDomains(ctx, "not-a-uuid")
	if err == nil {
		t.Errorf("expected error when passing invalid UUID, got nil")
	}
}
