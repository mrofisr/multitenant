# multitenant-domain-routing - Work Plan

## TL;DR (For humans)
<!-- Fill this LAST, after the detailed plan below is written, so it summarizes the REAL plan. -->
<!-- Plain English for a non-engineer: NO file paths, NO todo numbers, NO wave/agent/tool names. -->

**What you'll get:** An API-as-Router multitenant backend. Caddy forwards `labs.jawara.cloud` (admin) and `*.labs.jawara.cloud` (tenant traffic) to a Go API in Docker. The API acts as an intelligent reverse proxy, looking up the Host header in a PostgreSQL database and forwarding tenant requests to the correct local port/resource, while providing an API-key-protected admin interface at `labs.jawara.cloud` for managing domain-to-resource mappings.

**Why this approach:** This API-as-Router pivot (decided after you clarified the flow) is drastically simpler and more robust than generating Caddy config files. It eliminates all complexity around host file permissions, Caddy reloads, and container isolation breaking. Caddy just acts as a static entry point terminating TLS (via Cloudflare), and the Go API handles the dynamic routing.

**What it will NOT do:** 
- It will NOT generate Caddy configuration files dynamically (not needed anymore).
- It will NOT manage DNS or TLS certificates (Cloudflare/Caddy handle this natively).
- It will NOT manage per-tenant users, authentication, or billing (this is a routing control plane, not a full SaaS platform).

**Effort:** Medium (13 tasks: project scaffold, DB migrations, Docker compose, reverse proxy handler, admin CRUD, middleware, E2E testing).
**Risk:** Low - Uses standard Go reverse proxy libraries and standard multitenant database patterns. The primary risk is a misconfigured Host header masking the routing, which is mitigated by E2E testing.
**Decisions I made for you:** I opted for **app-level database isolation** (using parameterized `WHERE` clauses) rather than full Row-Level Security (RLS) in PostgreSQL. For a single-admin-key control plane without end-user DB access, RLS adds significant complexity and footguns (connection pooling leaks) without adding actual security value. I also placed the API behind a simple, constant-time API key check since this is a private admin tool. (You can veto these decisions).

Your next move: Approve the plan (or veto a decision), and I will start implementation (or run a high-accuracy review if you prefer). Full execution detail follows below.

---

> TL;DR (machine): Medium effort, Low risk. Go API reverse proxy with Postgres DB, static Caddy wildcard entry, admin CRUD endpoints for domain routing mapping.

## Scope
### Must have
- Docker Compose stack: Go API + PostgreSQL with local-path persistence
- Admin API endpoints (`/api/v1/*`): tenant/domain/resource CRUD protected by API key
- Reverse proxy handler: Host header → DB lookup → httputil.ReverseProxy to resource
- PostgreSQL schema: tenants, tenant_domains, tenant_resources with app-level tenant scoping
- Static Caddy wildcard config: `*.labs.jawara.cloud { reverse_proxy 127.0.0.1:8090 }`
- Health endpoint with DB connectivity check
- Cross-tenant isolation test
- End-to-end proxy test
- README with setup instructions

### Must NOT have (guardrails, anti-slop, scope boundaries)
- NO dynamic Caddy configuration (static wildcard only)
- NO Caddy file generation, reloads, or host filesystem writes
- NO systemd units or host-side automation
- NO RLS complexity (app-level WHERE tenant_id scoping instead)
- NO per-tenant authentication (single admin API key only)
- NO resource health monitoring or metrics
- NO dashboard/UI

## Verification strategy
> Zero human intervention - all verification is agent-executed.
- Test decision: tests-after with Go standard library testing
- Evidence: .omo/evidence/task-<N>-multitenant-domain-routing.txt

## Execution strategy
### Parallel execution waves
> Target 5-8 todos per wave. Fewer than 3 (except the final) means you under-split.

Wave 1 (Foundation): 1-4 (project setup, DB, Docker)
Wave 2 (Core Logic): 5-7 (repositories, proxy handler, admin handlers)
Wave 3 (Integration): 8-10 (middleware, health, Caddy config)
Wave 4 (Testing): 11-13 (isolation test, e2e test, README)

### Dependency matrix
| Todo | Depends on | Blocks | Can parallelize with |
| --- | --- | --- | --- |
| 1 | - | 5,7,8 | 2,3,4 |
| 2 | - | 5,11 | 1,3,4 |
| 3 | 1 | 6,7,10 | 2,4 |
| 4 | 1,3 | 12,13 | 2 |
| 5 | 1,2 | 6,7 | - |
| 6 | 1,5 | 12 | 7 |
| 7 | 1,5 | 11,12 | 6 |
| 8 | 1 | 7 | 9 |
| 9 | 1 | 12 | 8,10 |
| 10 | 3 | 12 | 8,9 |
| 11 | 2,7 | - | - |
| 12 | 4,6,7,9,10 | - | - |
| 13 | 4,10,12 | - | - |

## Todos
> Implementation + Test = ONE todo. Never separate.
<!-- APPEND TASK BATCHES BELOW THIS LINE WITH edit/apply_patch - never rewrite the headers above. -->

### Wave 1: Foundation

- [x] 1. Go project scaffolding + config loader
  What to do: `go mod init` already done (go.mod exists). Create `cmd/api/main.go` with stub loading config and starting Gin router on `:8090`. Create `internal/config/config.go` with `Config` struct (fields: `DBHost`, `DBPort`, `DBUser`, `DBPassword`, `DBName`, `APIKey`, `ListenAddr` default `:8090`) loaded via `os.Getenv` with defaults. Add `github.com/gin-gonic/gin` and `github.com/lib/pq` via `go get`. NO external env library (stdlib only).
  Must NOT do: do not add frameworks other than Gin; do not read `.env` file directly in code (docker-compose injects vars).
  Parallelization: Wave 1 | Blocked by: none | Blocks: 5,7,8
  References: go.mod:1-3 (module github.com/mroifsr/multitenant, Go 1.22.2)
  Acceptance criteria: `go build ./...` exits 0; `go run cmd/api/main.go` with `API_KEY=test` starts and logs "listening on :8090"; `internal/config/config_test.go` asserts defaults applied when env unset.
  QA scenarios: happy - `go test ./internal/config` passes, evidence `.omo/evidence/task-1-multitenant-domain-routing.txt`. failure - unset `API_KEY`, run binary, assert exits non-zero with clear error (fail-closed), evidence appended.
  Commit: Y | feat(api): scaffold Go project with config loader

- [x] 2. Database migrations: tenants, tenant_domains, tenant_resources
  What to do: Create `migrations/001_create_tenants.up.sql` / `.down.sql`, `002_create_tenant_domains.up.sql` / `.down.sql`, `003_create_tenant_resources.up.sql` / `.down.sql`. Schema: `tenants(id uuid PK default gen_random_uuid(), name varchar(255) unique not null, is_active boolean default true, created_at timestamptz default now())`. `tenant_domains(id uuid PK, tenant_id uuid FK->tenants(id) on delete cascade, domain varchar(255) unique not null, is_active boolean default true, created_at timestamptz default now())` with `CREATE INDEX idx_tenant_domains_domain ON tenant_domains(domain)` and `CREATE INDEX idx_tenant_domains_tenant ON tenant_domains(tenant_id)`. `tenant_resources(id uuid PK, tenant_id uuid FK->tenants(id) on delete cascade, domain_id uuid FK->tenant_domains(id) on delete cascade, host varchar(255) not null default '127.0.0.1', port integer not null check (port > 0 and port < 65536), path_prefix varchar(255) not null default '/', created_at timestamptz default now())` with index on `tenant_id`.
  Must NOT do: do not add RLS policies (app-level scoping); do not use serial/int ids, use uuid.
  Parallelization: Wave 1 | Blocked by: none | Blocks: 5,11
  References: Draft Decisions #5 (resource schema), #10 (app-level scoping)
  Acceptance criteria: `psql $DATABASE_URL -f migrations/001*.up.sql -f migrations/002*.up.sql -f migrations/003*.up.sql` exits 0; `\d tenant_domains` shows port check constraint; running `.down.sql` in reverse drops all tables.
  QA scenarios: happy - spin up postgres:16-alpine, apply migrations, evidence `.omo/evidence/task-2-multitenant-domain-routing.txt` (psql output + `\d+` dump). failure - apply migrations twice, assert second apply fails on unique constraint, evidence appended.
  Commit: Y | feat(db): add tenants, tenant_domains, tenant_resources migrations

- [x] 3. Dockerfile multi-stage build
  What to do: Create `Dockerfile` with builder stage (`golang:1.22-alpine`, `go build -o /api ./cmd/api`) and runtime stage (`alpine:3.20`, `addgroup -g 1000 apigroup && adduser -D -u 1000 -G apigroup apiuser`, `COPY --from=builder /api /api`, `USER apiuser`, `EXPOSE 8090`, `ENTRYPOINT ["/api"]`).
  Must NOT do: do not use scratch (need shell for debugging); do not run as root.
  Parallelization: Wave 1 | Blocked by: 1 | Blocks: 6,7,10
  References: Standard Go Docker multi-stage pattern
  Acceptance criteria: `docker build -t multitenant-api .` exits 0; `docker run --rm multitenant-api id` shows uid=1000; image under 50MB.
  QA scenarios: happy - `docker build -t multitenant-api:test .` succeeds and `docker run --rm multitenant-api:test id -u` prints `1000`, evidence `.omo/evidence/task-3-multitenant-domain-routing.txt`. failure - `docker run --rm multitenant-api:test touch /root/test` asserts permission denied, evidence appended.
  Commit: Y | feat(docker): add multi-stage Dockerfile

- [x] 4. docker-compose.yaml + .env.example
  What to do: Create `docker-compose.yaml` with `api` (build from local, `ports: ["127.0.0.1:8090:8090"]`, `env_file: .env`, `depends_on: [postgres]`) and `postgres` (`image: postgres:16-alpine`, `ports: ["127.0.0.1:5432:5432"]`, `env_file: .env`, `volumes: ["./data/postgres:/var/lib/postgresql/data"]`). Create `.env.example`: `POSTGRES_USER=multitenant`, `POSTGRES_PASSWORD=changeme`, `POSTGRES_DB=multitenant`, `DATABASE_URL=postgres://multitenant:changeme@postgres:5432/multitenant?sslmode=disable`, `API_KEY=changeme`. Add `.env` and `data/` to `.gitignore`.
  Must NOT do: do not commit real `.env`; do not hardcode credentials in compose file.
  Parallelization: Wave 1 | Blocked by: 1,3 | Blocks: 12,13
  References: User requirement "thidparty service saved data via local path"; draft Scope "API 127.0.0.1"
  Acceptance criteria: `docker compose config` validates; `docker compose up -d postgres && sleep 3 && docker compose exec postgres pg_isready` returns "accepting connections"; `./data/postgres` created after first run.
  QA scenarios: happy - `cp .env.example .env`, `docker compose up -d`, services healthy, evidence `.omo/evidence/task-4-multitenant-domain-routing.txt`. failure - `docker compose up` without `.env` fails with missing-env error, evidence appended.
  Commit: Y | feat(docker): add docker-compose with local-path postgres

### Wave 2: Core Logic

- [x] 5. Database repository layer
  What to do: Create `internal/db/db.go` connecting via `database/sql` + `lib/pq` driver. Create `internal/repository/tenant_repo.go`, `domain_repo.go`, `resource_repo.go`. Methods: `CreateTenant(ctx, name string) (*Tenant, error)`, `CreateDomain(ctx, tenantID, domain string) (*Domain, error)`, `FindDomainByHost(ctx, host string) (*Domain, error)` (used by proxy handler - no tenant filter needed since Host is globally unique), `ListTenantDomains(ctx, tenantID string) ([]*Domain, error)` (filtered `WHERE tenant_id = $1`), `CreateResource(ctx, tenantID, domainID, host string, port int, pathPrefix string) (*Resource, error)`, `FindResourceByDomainID(ctx, domainID string) (*Resource, error)`.
  Must NOT do: do not write an ORM (raw SQL only); do not skip `WHERE tenant_id = $1` filter on tenant-scoped list/read methods.
  Parallelization: Wave 2 | Blocked by: 1,2 | Blocks: 6,7
  References: Draft Decision #10 (app-level scoping), migrations from task 2
  Acceptance criteria: Repositories compile; `go test ./internal/repository/...` passes; `FindDomainByHost` returns `sql.ErrNoRows` for unknown host.
  QA scenarios: happy - `TestTenantIsolation` creates Tenant A + Domain A, Tenant B + Domain B, asserts `ListTenantDomains(TenantA.ID)` only returns Domain A, evidence `.omo/evidence/task-5-multitenant-domain-routing.txt`. failure - fetch domain belonging to Tenant A while filtering by Tenant B's ID, assert zero rows, evidence appended.
  Commit: Y | feat(db): add tenant, domain, resource repositories

- [x] 6. Reverse proxy handler (Host-based routing)
  What to do: Create `internal/handlers/proxy.go` with `ProxyHandler(repo *ResourceRepo) gin.HandlerFunc`. Logic: extract `c.Request.Host`, strip port if present. If `host == "labs.jawara.cloud"`, call `c.Next()` (let it fall through to admin routes - admin endpoints are registered separately). Otherwise, call `repo.FindDomainByHost(ctx, host)`. If not found, return 404 with JSON `{"error": "unknown domain"}`. If found, call `repo.FindResourceByDomainID(ctx, domain.ID)`, build target URL `http://{resource.Host}:{resource.Port}`, construct `httputil.NewSingleHostReverseProxy(targetURL)`, and call `proxy.ServeHTTP(c.Writer, c.Request)`. Preserve original Host header via `proxy.Director` override if needed for backend apps that check Host. Handle path_prefix by stripping/rewriting the request path if `resource.PathPrefix != "/"`.
  Must NOT do: do not cache DNS/resource lookups without an invalidation path (skip caching for v1, add later if performance requires); do not swallow proxy errors silently - log them.
  Parallelization: Wave 2 | Blocked by: 1,5 | Blocks: 12
  References: Go stdlib `net/http/httputil.ReverseProxy` docs; draft Decision #7 (httputil.ReverseProxy)
  Acceptance criteria: Given a registered domain+resource, a request with matching Host header is proxied and the response body matches the backend's response; unregistered Host returns 404.
  QA scenarios: happy - start a `httptest.Server` as fake backend, register it as a resource, send request with `Host: test.labs.jawara.cloud` to the proxy handler, assert response body matches backend, evidence `.omo/evidence/task-6-multitenant-domain-routing.txt`. failure - send request with unregistered Host, assert 404 + JSON error body, evidence appended.
  Commit: Y | feat(proxy): add Host-based reverse proxy handler

- [x] 7. Admin CRUD handlers
  What to do: Create `internal/handlers/admin/tenants.go`, `domains.go`, `resources.go`. Endpoints: `POST /api/v1/tenants` (body: `{name}`), `GET /api/v1/tenants`, `GET /api/v1/tenants/:id`, `POST /api/v1/tenants/:id/domains` (body: `{domain}`), `GET /api/v1/tenants/:id/domains`, `DELETE /api/v1/domains/:id`, `POST /api/v1/domains/:id/resources` (body: `{host, port, path_prefix}`), `GET /api/v1/domains/:id/resources`. Wire routes in `cmd/api/main.go` under a route group with API key middleware (task 8). Return proper HTTP status codes: 201 for creates, 200 for reads, 204 for deletes, 400 for validation errors, 404 for not-found.
  Must NOT do: do not allow creating a domain without an associated tenant; do not allow duplicate domain names (rely on DB unique constraint, return 409 on conflict).
  Parallelization: Wave 2 | Blocked by: 1,5,8 | Blocks: 11,12
  References: migrations from task 2, repositories from task 5
  Acceptance criteria: `POST /api/v1/tenants` with valid body returns 201 + tenant JSON with generated UUID; `POST /api/v1/tenants/:id/domains` with duplicate domain returns 409.
  QA scenarios: happy - full CRUD cycle test: create tenant → create domain → create resource → list all → delete domain, evidence `.omo/evidence/task-7-multitenant-domain-routing.txt`. failure - create domain with malformed body (missing `domain` field), assert 400 with validation error message, evidence appended.
  Commit: Y | feat(api): add admin CRUD handlers for tenants, domains, resources

### Wave 3: Integration

- [x] 8. API key authentication middleware
  What to do: Create `internal/middleware/auth.go` with `APIKeyAuth(expectedKey string) gin.HandlerFunc`. Read `X-API-Key` header, compare against `expectedKey` using `crypto/subtle.ConstantTimeCompare` (prevents timing attacks per Metis m4). If missing or mismatched, `c.AbortWithStatusJSON(401, gin.H{"error": "unauthorized"})`. Apply this middleware ONLY to the `/api/v1/*` route group in `cmd/api/main.go`, NOT to the catch-all proxy route (proxy traffic must remain transparent - it's end-user traffic, not admin traffic).
  Must NOT do: do not apply this middleware to the proxy handler route (would break end-user access to tenant resources); do not use `==` string comparison (timing attack risk).
  Parallelization: Wave 3 | Blocked by: 1 | Blocks: 7
  References: Metis finding m4 (API key timing attack); draft Decision #8 (API key protected admin endpoints)
  Acceptance criteria: Request to `/api/v1/tenants` without `X-API-Key` header returns 401; request with correct key succeeds; request to the proxy route (any other host) succeeds without any API key.
  QA scenarios: happy - request with correct `X-API-Key` reaches handler, evidence `.omo/evidence/task-8-multitenant-domain-routing.txt`. failure - request with wrong key returns 401 and does not reach handler (verify via a counter/flag in the mocked handler), evidence appended.
  Commit: Y | feat(auth): add constant-time API key middleware for admin routes

- [x] 9. Health check endpoint
  What to do: Create `internal/handlers/health.go` with `HealthHandler(db *sql.DB) gin.HandlerFunc`. Logic: run `db.PingContext(ctx)` with a 2s timeout; if it fails, return 503 + `{"status": "unhealthy", "error": "..."}`; if it succeeds, return 200 + `{"status": "healthy"}`. Register at `GET /api/v1/health` (unauthenticated - health checks should not require an API key, per standard practice).
  Must NOT do: do not require API key auth on this endpoint; do not block indefinitely on a hung DB connection (always use context timeout).
  Parallelization: Wave 3 | Blocked by: 1 | Blocks: 12
  References: Standard health-check pattern (DB connectivity check)
  Acceptance criteria: `curl http://127.0.0.1:8090/api/v1/health` returns 200 + `{"status":"healthy"}` when DB is up; returns 503 when DB is unreachable.
  QA scenarios: happy - with postgres running, `curl` returns 200, evidence `.omo/evidence/task-9-multitenant-domain-routing.txt`. failure - stop postgres container, `curl` returns 503 within 3 seconds (proves timeout works, not a hang), evidence appended.
  Commit: Y | feat(health): add DB-aware health check endpoint

- [x] 10. Static Caddy wildcard config
  What to do: Create `deployment/labs-wildcard.caddy` (a reference file the user copies to `/etc/caddy/sites/`, NOT auto-installed by this project since it modifies host state outside the scope of the Docker stack): content matches existing site security baseline (coraza_waf detection-only mode as seen in `9router.jawara.cloud.caddy`, TLS 1.2/1.3 hardening, header stripping) with TWO blocks: `labs.jawara.cloud { reverse_proxy 127.0.0.1:8090 }` for admin traffic, and `*.labs.jawara.cloud { reverse_proxy 127.0.0.1:8090 }` for tenant traffic. Both point to the same API port - the Go API's proxy handler distinguishes admin vs tenant traffic by checking Host header. Document in README (task 13) that the user must manually copy this file and run `sudo systemctl reload caddy` once, since the project does not touch host Caddy config automatically per user's clarified architecture (Caddy is a static one-time entry point, not managed by this system).
  Must NOT do: do not write directly to `/etc/caddy/sites/` from any automated process; do not assume Caddy admin API is available.
  Parallelization: Wave 3 | Blocked by: 3 | Blocks: 12
  References: /etc/caddy/sites/9router.jawara.cloud.caddy:1-28 (coraza_waf + TLS template), user's clarified architecture (Caddy = static wildcard entry point only)
  Acceptance criteria: `caddy validate --config deployment/labs-wildcard.caddy --adapter caddyfile` (run locally, not in CI since Caddy binary may not be present) produces valid syntax; content includes TWO blocks: `labs.jawara.cloud {` (admin) and `*.labs.jawara.cloud {` (tenants), both with `reverse_proxy 127.0.0.1:8090`.
  QA scenarios: happy - if `caddy` binary available locally, run `caddy validate --config deployment/labs-wildcard.caddy --adapter caddyfile`, evidence `.omo/evidence/task-10-multitenant-domain-routing.txt` (validation output). If caddy binary unavailable, evidence is a manual grep confirming both `labs.jawara.cloud {` and `*.labs.jawara.cloud {` and both `reverse_proxy 127.0.0.1:8090` lines are present in the file. failure - N/A (static file, no runtime failure mode to test; documented as a limitation in evidence file).
  Commit: Y | docs(caddy): add reference wildcard Caddyfile block for *.labs.jawara.cloud

### Wave 4: Testing & Documentation

- [x] 11. Cross-tenant isolation test
  What to do: Create `internal/repository/isolation_test.go` (or extend task 5's test file). Test scenario: create Tenant A with Domain A + Resource A, create Tenant B with Domain B + Resource B. Assert: `ListTenantDomains(ctx, TenantA.ID)` returns exactly 1 domain (Domain A only); `ListTenantDomains(ctx, TenantB.ID)` returns exactly 1 domain (Domain B only); attempting to read Domain B's resource while scoping by Tenant A's ID returns zero rows. This proves app-level `WHERE tenant_id = $1` scoping actually prevents cross-tenant data leakage (validates Decision #10, addresses the core risk RLS would have addressed).
  Must NOT do: do not test this against a mocked/stubbed repository - use a real Postgres test database (testcontainers-go or a docker-compose test instance).
  Parallelization: Wave 4 | Blocked by: 2,7 | Blocks: none
  References: Draft Decision #10 (app-level scoping rationale); task 5 repositories
  Acceptance criteria: Test suite creates 2 tenants with isolated data, asserts zero cross-tenant leakage across all three repository types (tenant/domain/resource).
  QA scenarios: happy - full isolation test passes against real Postgres, evidence `.omo/evidence/task-11-multitenant-domain-routing.txt` (test output showing 0 leaked rows). failure - intentionally omit the `WHERE tenant_id` filter in a copy of the query, confirm the test FAILS (proving the test itself is not a tautology), then revert, evidence appended.
  Commit: Y | test(db): add cross-tenant isolation test suite

- [x] 12. End-to-end proxy test
  What to do: Create `test/e2e/proxy_test.go` (build-tagged `e2e`, runs against a real `docker compose up` stack, not mocked). Flow: 1. start a fake backend on a local port using `httptest.NewServer` running in a goroutine bound to a fixed port (e.g. `:19999`) so it's reachable from the Docker container via `host.docker.internal` or `172.17.0.1` (document the Docker networking assumption in the test comment), 2. `POST /api/v1/tenants` with API key to create a tenant, 3. `POST /api/v1/tenants/:id/domains` to register `e2e-test.labs.jawara.cloud`, 4. `POST /api/v1/domains/:id/resources` pointing to the fake backend, 5. send a request to the API's proxy port with `Host: e2e-test.labs.jawara.cloud` header, 6. assert the response body matches what the fake backend returned.
  Must NOT do: do not run this test in the default `go test ./...` suite (use build tag `e2e` so it's opt-in, since it requires the full Docker stack running); do not skip cleanup (delete the test tenant/domain/resource after the test, or use a dedicated test DB).
  Parallelization: Wave 4 | Blocked by: 4,6,7,9,10 | Blocks: none
  References: task 6 (proxy handler), task 7 (admin handlers), task 4 (docker-compose)
  Acceptance criteria: `go test -tags=e2e ./test/e2e/...` against a running `docker compose up -d` stack passes, proving the full flow (admin API creates domain+resource → proxy handler routes matching Host header to that resource) works end-to-end.
  QA scenarios: happy - full flow test passes with matching Host header, evidence `.omo/evidence/task-12-multitenant-domain-routing.txt` (test output + curl trace). failure - send request with an unregistered Host header, assert 404 response, evidence appended.
  Commit: Y | test(e2e): add end-to-end proxy routing test

- [x] 13. README with setup and operations guide
  What to do: Create `README.md` covering: 1. **Architecture overview** (Cloudflare → Caddy wildcard → Go API reverse proxy → resources, with the ASCII diagram from the draft), 2. **Prerequisites** (Cloudflare DNS wildcard record for `*.labs.jawara.cloud` pointing to this server, existing Caddy installation), 3. **Setup steps** (`cp .env.example .env`, edit credentials, `docker compose up -d`, copy `deployment/labs-wildcard.caddy` to `/etc/caddy/sites/`, `sudo systemctl reload caddy`), 4. **API usage examples** (curl examples for creating a tenant, domain, and resource, with expected JSON responses), 5. **Troubleshooting** (checking `docker compose logs api`, verifying DB connectivity via `/api/v1/health`, common Host header mismatches).
  Must NOT do: do not include placeholder/lorem-ipsum content; every command example must be copy-pasteable and correct.
  Parallelization: Wave 4 | Blocked by: 4,10,12 | Blocks: none
  References: All prior tasks (README summarizes the full built system); draft Architecture Summary section
  Acceptance criteria: Every command in the README's setup section has been actually run and verified to work during this task (not just written from memory).
  QA scenarios: happy - follow the README from scratch on a clean checkout, verify `docker compose up -d` + a test API call succeeds per the documented steps, evidence `.omo/evidence/task-13-multitenant-domain-routing.txt` (transcript of following the README). failure - N/A (documentation task; evidence is the successful walkthrough itself).
  Commit: Y | docs: add README with setup and API usage guide

## Final verification wave
> Runs in parallel after ALL todos. ALL must APPROVE. Surface results and wait for the user's explicit okay before declaring complete.
- [x] F1. Plan compliance audit
- [x] F2. Code quality review
- [x] F3. Real manual QA
- [x] F4. Scope fidelity

## Commit strategy

## Success criteria
