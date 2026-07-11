CREATE TABLE tenant_domains (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    domain varchar(255) UNIQUE NOT NULL,
    is_active boolean DEFAULT true NOT NULL,
    created_at timestamptz DEFAULT now() NOT NULL
);

CREATE INDEX idx_tenant_domains_domain ON tenant_domains (domain);
CREATE INDEX idx_tenant_domains_tenant ON tenant_domains (tenant_id);
