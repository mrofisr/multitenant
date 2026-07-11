CREATE TABLE tenant_resources (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    domain_id uuid NOT NULL REFERENCES tenant_domains(id) ON DELETE CASCADE,
    host varchar(255) NOT NULL DEFAULT '127.0.0.1',
    port integer NOT NULL CHECK (port > 0 AND port < 65536),
    path_prefix varchar(255) NOT NULL DEFAULT '/',
    created_at timestamptz DEFAULT now() NOT NULL
);

CREATE INDEX idx_tenant_resources_tenant ON tenant_resources (tenant_id);
