# Multitenant Database Migrations

## Apply Order
1. `001_create_tenants.up.sql` - Core tenant table
2. `002_create_tenant_domains.up.sql` - Domain routing table
3. `003_create_tenant_resources.up.sql` - Resource mapping table

## Rollback Order
Apply down migrations in reverse order (003, 002, 001).

## Architecture Note
These migrations implement app-level tenant scoping via explicit `WHERE tenant_id = ?` clauses in application queries, not Postgres Row-Level Security policies.
