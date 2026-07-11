package repository

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// Tenant represents a row in the tenants table.
type Tenant struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	IsActive  bool      `json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
}

// TenantRepo handles database operations for the tenants table.
type TenantRepo struct {
	db *sql.DB
}

// NewTenantRepo creates a new TenantRepo.
func NewTenantRepo(db *sql.DB) *TenantRepo {
	return &TenantRepo{db: db}
}

// CreateTenant inserts a new tenant into the database and returns the generated struct.
func (r *TenantRepo) CreateTenant(ctx context.Context, name string) (*Tenant, error) {
	query := `
		INSERT INTO tenants (name) 
		VALUES ($1) 
		RETURNING id, name, is_active, created_at
	`

	t := &Tenant{}
	err := r.db.QueryRowContext(ctx, query, name).Scan(
		&t.ID,
		&t.Name,
		&t.IsActive,
		&t.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create tenant: %w", err)
	}

	return t, nil
}

// ListTenants returns all tenants ordered by creation date.
func (r *TenantRepo) ListTenants(ctx context.Context) ([]*Tenant, error) {
	query := `
		SELECT id, name, is_active, created_at 
		FROM tenants 
		ORDER BY created_at DESC
	`

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to list tenants: %w", err)
	}
	defer rows.Close()

	var tenants []*Tenant
	for rows.Next() {
		t := &Tenant{}
		err := rows.Scan(
			&t.ID,
			&t.Name,
			&t.IsActive,
			&t.CreatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan tenant row: %w", err)
		}
		tenants = append(tenants, t)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to iterate tenant rows: %w", err)
	}

	return tenants, nil
}

// GetTenantByID retrieves a tenant by ID.
func (r *TenantRepo) GetTenantByID(ctx context.Context, tenantID string) (*Tenant, error) {
	query := `
		SELECT id, name, is_active, created_at 
		FROM tenants 
		WHERE id = $1
	`

	t := &Tenant{}
	err := r.db.QueryRowContext(ctx, query, tenantID).Scan(
		&t.ID,
		&t.Name,
		&t.IsActive,
		&t.CreatedAt,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, sql.ErrNoRows
		}
		return nil, fmt.Errorf("failed to get tenant by ID: %w", err)
	}

	return t, nil
}
