---
slug: multitenant-domain-routing
status: drafting
intent: unclear
pending-action: write .omo/plans/multitenant-domain-routing.md
approach: API-as-Router architecture - Caddy wildcard proxy to Go API reverse proxy
---

# Draft: multitenant-domain-routing

## Components (topology ledger)
<!-- Lock the SHAPE before depth. One row per top-level component that can succeed or fail independently. -->
<!-- id | outcome (one line) | status: active|deferred | evidence path -->

| id | outcome | status | evidence path |
|----|---------|--------|---------------|
| C1 | Database schema: tenants/tenant_domains/tenant_resources (app-level tenant scoping, no RLS) | active | migrations/*.sql |
| C2 | Go API: admin CRUD endpoints (domain/tenant/resource management via API key) | active | internal/handlers/admin/ |
| C3 | Go API: reverse proxy handler (Host header → DB lookup → httputil.ReverseProxy) | active | internal/handlers/proxy.go |
| C4 | Middleware: API key auth for admin endpoints, host-based routing for proxy traffic | active | internal/middleware/ |
| C5 | Dockerfile multi-stage build (standard Go app, no special host permissions needed) | active | Dockerfile |
| C6 | docker-compose.yaml: API (127.0.0.1:8090) + postgres (127.0.0.1:5432) + volumes | active | docker-compose.yaml, .env.example |
| C7 | Static Caddy config: single wildcard block *.labs.jawara.cloud → 127.0.0.1:8090 | active | /etc/caddy/sites/labs-wildcard.caddy |
| C8 | Health endpoint /health (DB connection + reverse proxy readiness check) | active | internal/handlers/health.go |
| C9 | README: Caddy wildcard setup, API examples, Docker setup, troubleshooting | active | README.md |

## Decisions (with rationale)

1. **Architecture: API-as-Router (PIVOTAL CHANGE)** - User clarified flow: Caddy wildcard proxy → Go API reverse proxy → resources. Eliminates ALL Metis blockers (no file generation, no host permissions, no reloads). Much simpler and more maintainable.
2. **Deployment: Docker Compose** - User requirement, API via 127.0.0.1 only, third-party services with local volume mounts
3. **Caddy: ONE static wildcard block** - `*.labs.jawara.cloud { reverse_proxy 127.0.0.1:8090 }` handles all traffic, zero dynamic config needed
4. **TLS: Cloudflare handles wildcard TLS** - Since traffic flows through Cloudflare first, they can provide the `*.labs.jawara.cloud` certificate. Caddy can use Full/Flexible SSL mode.
5. **Database: PostgreSQL with app-level tenant scoping** - Simple `WHERE tenant_id = $1` in repositories, no RLS complexity needed for this use case
6. **API framework: Gin** - Fast, good middleware ecosystem, built-in reverse proxy support via httputil
7. **Reverse proxy: httputil.ReverseProxy** - Standard library, handles all proxy concerns (headers, websockets, etc.)
8. **Admin API: API key protected endpoints** - `/api/v1/tenants`, `/api/v1/domains` for CRUD operations  
9. **Proxy routing: Host header lookup** - Every non-admin request does DB lookup by Host header to find target resource
10. **Resource definition: Port-based localhost backends** - Schema: `{host: "127.0.0.1", port: int, path_prefix: "/"}` for docker-compose local services

## Open assumptions (announced defaults)
<!-- Intent is UNCLEAR: research resolves ambiguity, defaults are adopted (not asked), and each is surfaced in the plan's human TL;DR for veto. -->
<!-- assumption | adopted default | rationale | reversible? -->

| Assumption | Default | Rationale | Reversible? |
|------------|---------|-----------|-------------|
| Deployment | Docker Compose with bind mounts | User requirement, development-friendly, matches typical deployment | Yes - can migrate to k8s later |
| API port | 8090 (exposed as 127.0.0.1:8090) | Avoids conflicts with existing services (8080 taken by siakad) | Yes - env var configurable |
| Postgres port | 127.0.0.1:5432 | Standard port, localhost-only per requirement | Yes - env var configurable |
| Volume strategy | Named volumes for DB, bind mount for config generation | DB persistence + direct Caddy config writes | Yes - can switch to all named volumes |
| Config write location | /etc/caddy/sites via bind mount | Must match host Caddy import path | No - bound to existing Caddy setup |
| Reload mechanism | Docker exec caddy reload | Simplest, works with existing systemd service | Yes - can switch to API/signal |

## Findings (cited - path:lines)

### Research: Caddy Integration (bg_9c160f2c)
- **File-based + reload**: Best for existing setup (no Admin API enabled), 10-50ms reload time, human-readable
- **On-demand TLS**: Requires `ask` endpoint to prevent abuse, gates cert issuance against verified domains table
- **Admin API**: Would require enabling `--resume` flag (system change), 1-5ms updates, requires auth/unix socket
- **Wildcard cert**: Requires DNS challenge plugin (not installed), single cert for all subdomains
- **Recommendation**: File-based config generation + `caddy reload` matches existing pattern, minimal system changes

### Research: Go Multitenant Patterns (bg_6bc6a6bd)
- **Tenant resolution**: Domain lookup via middleware (host header → tenant_domains table → tenant_id in context)
- **Database schema**: Shared schema + tenant_id FK + RLS (`FORCE ROW LEVEL SECURITY`, `SET LOCAL` per-transaction)
- **Auth pattern**: JWT tenant claim verification + cross-check against resolved tenant (defense against claim forging)
- **Postgres indexes**: Composite indexes leading with tenant_id to avoid RLS sequential scans
- **Framework**: Gin recommended (fast, good middleware, matches Go 1.22.2 ecosystem)
- **Caddy integration**: Generate .caddy files per domain, trigger reload via systemctl or caddy reload command

### Existing Infrastructure
- Caddy v2.11.4 at /etc/caddy with coraza_waf security plugin
- File-based config: /etc/caddy/Caddyfile imports /etc/caddy/sites/*.caddy
- NO Admin API enabled (uses --config mode, not --resume)
- NO DNS plugins for wildcard cert automation (only tls.ech.publishers.dns for ECH)
- Existing sites: 9router (port 20128), monitoring (3001), n8n (3128 via squid), siakad (8080), port80 (file_server)
- All sites use: coraza_waf, TLS 1.2/1.3 hardening, header stripping, JSON logging
- Service: systemd caddy.service, runs as caddy:caddy user

### Project State  
- Greenfield Go project: go.mod only (github.com/mroifsr/multitenant, Go 1.22.2)
- Target: *.labs.jawara.cloud wildcard routing
- No existing code, database, or API structure

## Decisions (with rationale)

## Scope IN

- **Dockerfile** for Go API (multi-stage build, standard non-root user, no special permissions)
- **docker-compose.yaml**: API (127.0.0.1:8090) + PostgreSQL (127.0.0.1:5432) + local-path volumes
- **.env.example**: Template for DATABASE_URL, API_KEY, postgres credentials (actual .env gitignored)
- Go API with TWO distinct traffic paths:
  1. **Admin endpoints** (`/api/v1/*`): API key protected CRUD for tenants/domains/resources
  2. **Proxy traffic** (all other `*.labs.jawara.cloud` requests): Host header lookup → reverse proxy to resource
- PostgreSQL schema: tenants, tenant_domains, tenant_resources (app-level `WHERE tenant_id = $1` scoping)
- Reverse proxy handler: stdlib `httputil.ReverseProxy` with Host header routing
- Middleware: API key auth for `/api/v1/*` paths only, transparent proxy for all other traffic
- Health endpoint: `/api/v1/health` (DB connection + basic readiness check)
- Database migrations: up/down SQL with migration runner
- Static Caddy config: ONE wildcard block `*.labs.jawara.cloud { reverse_proxy 127.0.0.1:8090 }`
- Cross-tenant isolation test: prove tenant A cannot access tenant B's domains via API
- End-to-end test: POST domain → GET via Host header → verify proxied to correct resource
- README: Caddy wildcard setup, Cloudflare TLS notes, docker-compose setup, API examples

## Scope OUT (Must NOT have)

- NO dynamic Caddy config generation (static wildcard block only)
- NO Caddy admin API usage
- NO systemd units or host-side watchers (not needed anymore)
- NO file permission complexity (no host filesystem writes)
- NO DNS management/automation (domains pre-exist in DNS, Cloudflare handles)
- NO wildcard certificate in Caddy (Cloudflare terminates TLS, or Cloudflare plugin if needed)
- NO user/tenant authentication system (API key only for admin endpoints)
- NO JWT/OAuth/session management
- NO per-tenant API keys (single global admin key)
- NO billing/metering/quotas
- NO multi-region/HA/clustering
- NO Kubernetes/orchestration manifests
- NO dashboard/UI (API only)
- NO Prometheus metrics export (future enhancement)
- NO resource health monitoring (use existing monitoring stack)
- NO log aggregation beyond stdout

## Open questions

(All resolved via research and user clarification)

## Architecture Summary

```
Cloudflare (labs.jawara.cloud + *.labs.jawara.cloud) 
    ↓
Caddy (TWO static blocks)
    labs.jawara.cloud { reverse_proxy 127.0.0.1:8090 }        # Admin
    *.labs.jawara.cloud { reverse_proxy 127.0.0.1:8090 }      # Tenants
    ↓
Go API (:8090) - reads Host header, acts as reverse proxy
    ├─ labs.jawara.cloud → Admin CRUD endpoints (API key protected)
    ├─ subdomain-a.labs.jawara.cloud → 127.0.0.1:3001 (resource A)
    ├─ subdomain-b.labs.jawara.cloud → 127.0.0.1:8080 (resource B) 
    └─ subdomain-c.labs.jawara.cloud → 127.0.0.1:9000 (resource C)
```

**Key insight:** Caddy needs ZERO dynamic configuration. Two static blocks forward both apex (`labs.jawara.cloud` for admin) and wildcard (`*.labs.jawara.cloud` for tenants) traffic to your Go API, which acts as an intelligent reverse proxy based on Host header lookup.

## Approval gate
status: awaiting-approval

**Pending action:** write .omo/plans/multitenant-domain-routing.md

**ARCHITECTURE PIVOT:** You clarified that Caddy should just be a wildcard entry point (`*.labs.jawara.cloud`), and the Go API acts as the router (reverse proxy) to resources. This is MUCH simpler than the original file-generation approach.

**NEW Approach (API-as-Router):**
```
Cloudflare → Caddy (*.labs wildcard) → Go API (reverse proxy based on Host) → Resource
```

**What this eliminates:**
- ✅ NO Caddy file generation complexity
- ✅ NO host/container file permission issues (both Metis blockers)
- ✅ NO systemd path units or reload mechanisms
- ✅ NO bind mounts to host filesystem

**What this requires:**
- Go API handles TWO traffic types: admin CRUD (`/api/v1/*` with API key) + proxy traffic (everything else via Host lookup)
- Standard library `httputil.ReverseProxy` for routing
- Cloudflare handles wildcard TLS (or Caddy with Cloudflare plugin if you want end-to-end)

**Decisions I made for you (all reversible):**
- **API-as-Router architecture** - Go API is the intelligent reverse proxy, Caddy is just a static wildcard entry
- **Docker deployment** - API at 127.0.0.1:8090, PostgreSQL at 127.0.0.1:5432
- **App-level tenant scoping** - Simple `WHERE tenant_id = $1`, no RLS complexity
- **Single global API key** - Protects admin endpoints only, proxy traffic is transparent

Ready to proceed with the new simplified plan?
