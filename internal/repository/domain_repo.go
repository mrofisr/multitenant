package repository

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// Domain represents a row in the tenant_domains table.
type Domain struct {
	ID        string    `json:"id"`
	TenantID  string    `json:"tenant_id"`
	Domain    string    `json:"domain"`
	IsActive  bool      `json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
}

// DomainRepo handles database operations for the tenant_domains table.
type DomainRepo struct {
	db *sql.DB
}

// NewDomainRepo creates a new DomainRepo.
func NewDomainRepo(db *sql.DB) *DomainRepo {
	return &DomainRepo{db: db}
}

// CreateDomain inserts a new domain into the database and returns the generated struct.
func (r *DomainRepo) CreateDomain(ctx context.Context, tenantID, domain string) (*Domain, error) {
	query := `
		INSERT INTO tenant_domains (tenant_id, domain) 
		VALUES ($1, $2) 
		RETURNING id, tenant_id, domain, is_active, created_at
	`

	d := &Domain{}
	err := r.db.QueryRowContext(ctx, query, tenantID, domain).Scan(
		&d.ID,
		&d.TenantID,
		&d.Domain,
		&d.IsActive,
		&d.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create domain: %w", err)
	}

	return d, nil
}

// FindDomainByHost looks up a domain by hostname (globally unique, no tenant filter).
func (r *DomainRepo) FindDomainByHost(ctx context.Context, host string) (*Domain, error) {
	query := `
		SELECT id, tenant_id, domain, is_active, created_at 
		FROM tenant_domains 
		WHERE domain = $1
	`

	d := &Domain{}
	err := r.db.QueryRowContext(ctx, query, host).Scan(
		&d.ID,
		&d.TenantID,
		&d.Domain,
		&d.IsActive,
		&d.CreatedAt,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, sql.ErrNoRows
		}
		return nil, fmt.Errorf("failed to find domain by host: %w", err)
	}

	return d, nil
}

// ListTenantDomains returns all domains for a specific tenant (app-level tenant isolation).
func (r *DomainRepo) ListTenantDomains(ctx context.Context, tenantID string) ([]*Domain, error) {
	query := `
		SELECT id, tenant_id, domain, is_active, created_at 
		FROM tenant_domains 
		WHERE tenant_id = $1
		ORDER BY created_at DESC
	`

	rows, err := r.db.QueryContext(ctx, query, tenantID)
	if err != nil {
		return nil, fmt.Errorf("failed to list tenant domains: %w", err)
	}
	defer rows.Close()

	var domains []*Domain
	for rows.Next() {
		d := &Domain{}
		err := rows.Scan(
			&d.ID,
			&d.TenantID,
			&d.Domain,
			&d.IsActive,
			&d.CreatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan domain row: %w", err)
		}
		domains = append(domains, d)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to iterate domain rows: %w", err)
	}

	return domains, nil
}

// UpdateStatus updates the is_active status of a domain.
func (r *DomainRepo) UpdateStatus(ctx context.Context, domainID, status string) error {
	var isActive bool
	switch status {
	case "active":
		isActive = true
	case "inactive", "pending", "failed":
		isActive = false
	default:
		return fmt.Errorf("invalid status: %s", status)
	}

	query := `UPDATE tenant_domains SET is_active = $1 WHERE id = $2`

	result, err := r.db.ExecContext(ctx, query, isActive, domainID)
	if err != nil {
		return fmt.Errorf("failed to update domain status: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to get rows affected: %w", err)
	}

	if rowsAffected == 0 {
		return sql.ErrNoRows
	}

	return nil
}

// GetDomainByID retrieves a domain by ID.
func (r *DomainRepo) GetDomainByID(ctx context.Context, domainID string) (*Domain, error) {
	query := `
		SELECT id, tenant_id, domain, is_active, created_at 
		FROM tenant_domains 
		WHERE id = $1
	`

	d := &Domain{}
	err := r.db.QueryRowContext(ctx, query, domainID).Scan(
		&d.ID,
		&d.TenantID,
		&d.Domain,
		&d.IsActive,
		&d.CreatedAt,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, sql.ErrNoRows
		}
		return nil, fmt.Errorf("failed to get domain by ID: %w", err)
	}

	return d, nil
}

// DeleteDomain removes a domain by ID. Returns sql.ErrNoRows if no domain matched.
func (r *DomainRepo) DeleteDomain(ctx context.Context, domainID string) error {
	query := `DELETE FROM tenant_domains WHERE id = $1`

	result, err := r.db.ExecContext(ctx, query, domainID)
	if err != nil {
		return fmt.Errorf("failed to delete domain: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to get rows affected: %w", err)
	}

	if rowsAffected == 0 {
		return sql.ErrNoRows
	}

	return nil
}
