package repository

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// Resource represents a row in the tenant_resources table.
type Resource struct {
	ID         string    `json:"id"`
	TenantID   string    `json:"tenant_id"`
	DomainID   string    `json:"domain_id"`
	Host       string    `json:"host"`
	Port       int       `json:"port"`
	PathPrefix string    `json:"path_prefix"`
	CreatedAt  time.Time `json:"created_at"`
}

// ResourceRepo handles database operations for the tenant_resources table.
type ResourceRepo struct {
	db *sql.DB
}

// NewResourceRepo creates a new ResourceRepo.
func NewResourceRepo(db *sql.DB) *ResourceRepo {
	return &ResourceRepo{db: db}
}

// CreateResource inserts a new resource into the database and returns the generated struct.
func (r *ResourceRepo) CreateResource(ctx context.Context, tenantID, domainID, host string, port int, pathPrefix string) (*Resource, error) {
	query := `
		INSERT INTO tenant_resources (tenant_id, domain_id, host, port, path_prefix) 
		VALUES ($1, $2, $3, $4, $5) 
		RETURNING id, tenant_id, domain_id, host, port, path_prefix, created_at
	`

	res := &Resource{}
	err := r.db.QueryRowContext(ctx, query, tenantID, domainID, host, port, pathPrefix).Scan(
		&res.ID,
		&res.TenantID,
		&res.DomainID,
		&res.Host,
		&res.Port,
		&res.PathPrefix,
		&res.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create resource: %w", err)
	}

	return res, nil
}

// FindResourceByDomainID looks up a resource by domain_id (no tenant filter, used by proxy handler).
func (r *ResourceRepo) FindResourceByDomainID(ctx context.Context, domainID string) (*Resource, error) {
	query := `
		SELECT id, tenant_id, domain_id, host, port, path_prefix, created_at 
		FROM tenant_resources 
		WHERE domain_id = $1
	`

	res := &Resource{}
	err := r.db.QueryRowContext(ctx, query, domainID).Scan(
		&res.ID,
		&res.TenantID,
		&res.DomainID,
		&res.Host,
		&res.Port,
		&res.PathPrefix,
		&res.CreatedAt,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, sql.ErrNoRows
		}
		return nil, fmt.Errorf("failed to find resource by domain ID: %w", err)
	}

	return res, nil
}

// GetTenantResource retrieves a resource scoped by both tenant_id and domain_id.
// This method enforces app-level tenant isolation by requiring both filters.
// Used in isolation tests to prove cross-tenant data leakage is prevented.
func (r *ResourceRepo) GetTenantResource(ctx context.Context, tenantID, domainID string) (*Resource, error) {
	query := `
		SELECT id, tenant_id, domain_id, host, port, path_prefix, created_at 
		FROM tenant_resources 
		WHERE domain_id = $1 AND tenant_id = $2
	`

	res := &Resource{}
	err := r.db.QueryRowContext(ctx, query, domainID, tenantID).Scan(
		&res.ID,
		&res.TenantID,
		&res.DomainID,
		&res.Host,
		&res.Port,
		&res.PathPrefix,
		&res.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to get tenant resource: %w", err)
	}

	return res, nil
}

// ListDomainResources returns all resources for a specific domain.
func (r *ResourceRepo) ListDomainResources(ctx context.Context, domainID string) ([]*Resource, error) {
	query := `
		SELECT id, tenant_id, domain_id, host, port, path_prefix, created_at 
		FROM tenant_resources 
		WHERE domain_id = $1
		ORDER BY created_at DESC
	`

	rows, err := r.db.QueryContext(ctx, query, domainID)
	if err != nil {
		return nil, fmt.Errorf("failed to list domain resources: %w", err)
	}
	defer rows.Close()

	var resources []*Resource
	for rows.Next() {
		res := &Resource{}
		err := rows.Scan(
			&res.ID,
			&res.TenantID,
			&res.DomainID,
			&res.Host,
			&res.Port,
			&res.PathPrefix,
			&res.CreatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan resource row: %w", err)
		}
		resources = append(resources, res)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to iterate resource rows: %w", err)
	}

	return resources, nil
}
