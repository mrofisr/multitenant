# Multitenant Domain Routing System

A production-ready intelligent reverse proxy system that routes tenant subdomains to backend resources based on database configuration.

## Architecture Overview

```
┌──────────────┐
│  Cloudflare  │  DNS: labs.jawara.cloud (apex)
│     DNS      │       *.labs.jawara.cloud (wildcard)
└──────┬───────┘
       │ Points to server IP
       ▼
┌──────────────┐
│    Caddy     │  Static entry point (port 443)
│  Web Server  │  Handles TLS termination, WAF, headers
└──────┬───────┘
       │ Reverse proxy to 127.0.0.1:8090
       ▼
┌──────────────┐
│   Go API     │  Intelligent router (port 8090)
│   Service    │  Reads Host header, queries DB,
└──────┬───────┘  proxies to tenant resources
       │
       ▼
┌──────────────┐
│   Backend    │  Tenant-specific services
│  Resources   │  (web apps, APIs, etc.)
└──────────────┘
```

**Request Flow:**
1. Client requests `tenant1.labs.jawara.cloud`
2. Cloudflare DNS resolves to server IP
3. Caddy receives HTTPS request, terminates TLS, applies WAF
4. Caddy forwards to Go API at `127.0.0.1:8090` with original Host header
5. Go API extracts `tenant1` subdomain from Host header
6. Go API queries PostgreSQL for domain → resource mapping
7. Go API reverse-proxies request to configured backend (e.g., `http://10.0.0.5:3000`)
8. Backend response flows back through the chain

## Prerequisites

### Required Infrastructure

1. **Cloudflare DNS Configuration**
   - Apex record: `labs.jawara.cloud` → Your server IP (A record)
   - Wildcard record: `*.labs.jawara.cloud` → Your server IP (A record)
   - Proxy status: Can be enabled (orange cloud) or disabled (grey cloud)

2. **Server Requirements**
   - Linux server with Docker and Docker Compose installed
   - Caddy web server already running and managing `/etc/caddy/sites/`
   - Port 443 available for Caddy (TLS)
   - Port 8090 available for Go API (localhost only)

3. **Backend Resources**
   - Any HTTP services you want to expose via tenant subdomains
   - Resources must be network-accessible from the API server

## Setup Steps

### 1. Clone and Configure

```bash
cd /home/ubuntu/Documents/projects
git clone <repository-url> multitenant
cd multitenant
```

### 2. Environment Configuration

Copy the example environment file and edit with your credentials:

```bash
cp .env.example .env
```

Edit `.env` and update:

```env
# Database credentials
POSTGRES_USER=multitenant
POSTGRES_PASSWORD=your-secure-password-here
POSTGRES_DB=multitenant
DATABASE_URL=postgres://multitenant:your-secure-password-here@postgres:5432/multitenant?sslmode=disable

# Database connection for API service
DB_HOST=postgres
DB_PORT=5432
DB_USER=multitenant
DB_PASSWORD=your-secure-password-here
DB_NAME=multitenant

# API authentication
API_KEY=your-secure-api-key-here
```

**Important:** Replace `changeme` and `your-secure-*` placeholders with actual secure values.

### 3. Start Services

```bash
docker compose up -d
```

Verify services are running:

```bash
docker compose ps
docker compose logs -f api
```

### 4. Configure Caddy

Copy the Caddy configuration to your sites directory:

```bash
sudo cp deployment/labs-wildcard.caddy /etc/caddy/sites/labs-wildcard.caddy
```

Reload Caddy to apply the configuration:

```bash
sudo systemctl reload caddy
```

Verify Caddy loaded the configuration successfully:

```bash
sudo systemctl status caddy
sudo caddy validate --config /etc/caddy/Caddyfile
```

### 5. Verify Installation

Check the health endpoint:

```bash
curl -s http://127.0.0.1:8090/api/v1/health
```

Expected output:
```json
{"status":"ok","database":"connected"}
```

## API Usage Examples

All admin API endpoints require the `X-API-Key` header matching the `API_KEY` value in your `.env` file. These routes are only reachable when the request's `Host` header is `labs.jawara.cloud` (the apex domain) — the API's `ProxyHandler` middleware intercepts every other Host and treats it as tenant traffic to be proxied instead.

**Base URL:** `https://labs.jawara.cloud/api/v1`

### Create a Tenant

```bash
curl -X POST https://labs.jawara.cloud/api/v1/tenants \
  -H "Content-Type: application/json" \
  -H "X-API-Key: your-secure-api-key-here" \
  -d '{
    "name": "Acme Corporation"
  }'
```

**Response (201 Created):**
```json
{
  "id": "01J2ABCDEFGHIJKLMNOPQRSTUV",
  "name": "Acme Corporation",
  "is_active": true,
  "created_at": "2026-07-09T01:00:00Z"
}
```

Save the `id` value for subsequent operations.

### Create a Domain for the Tenant

```bash
curl -X POST https://labs.jawara.cloud/api/v1/tenants/01J2ABCDEFGHIJKLMNOPQRSTUV/domains \
  -H "Content-Type: application/json" \
  -H "X-API-Key: your-secure-api-key-here" \
  -d '{
    "domain": "acme.labs.jawara.cloud"
  }'
```

**Response (201 Created):**
```json
{
  "id": "01J2XYZABCDEFGHIJKLMNOPQRS",
  "tenant_id": "01J2ABCDEFGHIJKLMNOPQRSTUV",
  "domain": "acme.labs.jawara.cloud",
  "is_active": true,
  "created_at": "2026-07-09T01:05:00Z"
}
```

### Map a Resource to the Domain

```bash
curl -X POST https://labs.jawara.cloud/api/v1/domains/01J2XYZABCDEFGHIJKLMNOPQRS/resources \
  -H "Content-Type: application/json" \
  -H "X-API-Key: your-secure-api-key-here" \
  -d '{
    "host": "10.0.0.5",
    "port": 3000,
    "path_prefix": "/"
  }'
```

**Response (201 Created):**
```json
{
  "id": "01J2PQRSTUVWXYZABCDEFGHIJK",
  "tenant_id": "01J2ABCDEFGHIJKLMNOPQRSTUV",
  "domain_id": "01J2XYZABCDEFGHIJKLMNOPQRS",
  "host": "10.0.0.5",
  "port": 3000,
  "path_prefix": "/",
  "created_at": "2026-07-09T01:10:00Z"
}
```

If `path_prefix` is omitted from the request body, the API defaults it to `/`.

### Test the Routing

Once configured, requests to the tenant subdomain will be routed to the backend resource:

```bash
curl -v https://acme.labs.jawara.cloud/
```

The Go API will:
1. Extract `acme.labs.jawara.cloud` from the Host header
2. Query the database for the matching domain
3. Find the associated resource (`10.0.0.5:3000`)
4. Reverse-proxy the request to `http://10.0.0.5:3000/`
5. Return the response

### List Tenants

```bash
curl https://labs.jawara.cloud/api/v1/tenants \
  -H "X-API-Key: your-secure-api-key-here"
```

### List Domains for a Tenant

```bash
curl https://labs.jawara.cloud/api/v1/tenants/01J2ABCDEFGHIJKLMNOPQRSTUV/domains \
  -H "X-API-Key: your-secure-api-key-here"
```

### List Resources for a Domain

```bash
curl https://labs.jawara.cloud/api/v1/domains/01J2XYZABCDEFGHIJKLMNOPQRS/resources \
  -H "X-API-Key: your-secure-api-key-here"
```

## Troubleshooting

### Check API Logs

View real-time logs from the Go API service:

```bash
docker compose logs -f api
```

Look for routing decisions, database queries, and proxy operations.

### Verify Database Connection

Test the health endpoint (does not require `X-API-Key`):

```bash
curl -s -H "Host: labs.jawara.cloud" http://127.0.0.1:8090/api/v1/health
```

If the database is not connected, check:
- PostgreSQL container is running: `docker compose ps`
- Database credentials in `.env` are correct
- Network connectivity between containers

### Common Issues

#### 404 Not Found on Tenant Subdomain

**Symptom:** `curl https://tenant1.labs.jawara.cloud/` returns 404

**Causes:**
1. Domain not registered in database
2. No resource mapped to the domain
3. Host header mismatch

**Debug steps:**
```bash
# Check if domain exists
curl https://labs.jawara.cloud/api/v1/tenants \
  -H "X-API-Key: your-api-key" | jq

# Check API logs for Host header value
docker compose logs api | grep -i "host:"
```

#### 502 Bad Gateway

**Symptom:** Request reaches the API but fails to connect to backend

**Causes:**
1. Backend resource is down or unreachable
2. Incorrect host/port in resource configuration
3. Network connectivity issues

**Debug steps:**
```bash
# Test backend directly from API container
docker compose exec api wget -O- http://10.0.0.5:3000/

# Check resource configuration
curl https://labs.jawara.cloud/api/v1/domains/{domain-id}/resources \
  -H "X-API-Key: your-api-key"
```

#### 401 Unauthorized on Admin Endpoints

**Symptom:** API returns 401 when calling admin endpoints

**Cause:** Missing or incorrect `X-API-Key` header

**Solution:** Ensure the `X-API-Key` header matches the `API_KEY` value in `.env` and the request uses `Host: labs.jawara.cloud` to pass the `ProxyHandler` middleware.

#### Caddy Not Forwarding Requests

**Symptom:** No requests reaching the Go API

**Debug steps:**
```bash
# Check Caddy is listening
sudo systemctl status caddy

# Check Caddy logs
sudo journalctl -u caddy -f

# Verify Caddy configuration
sudo caddy validate --config /etc/caddy/Caddyfile

# Test direct connection to API
curl -H "Host: labs.jawara.cloud" http://127.0.0.1:8090/api/v1/health
```

#### DNS Not Resolving

**Symptom:** Domain doesn't resolve to your server

**Debug steps:**
```bash
# Check DNS resolution
dig labs.jawara.cloud
dig acme.labs.jawara.cloud

# Both should return your server's IP address
```

**Solution:** Verify Cloudflare DNS records are correctly configured with wildcard support.

## Directory Structure

```
multitenant/
├── cmd/
│   └── api/            # API service entrypoint
├── deployment/
│   └── labs-wildcard.caddy  # Caddy configuration reference
├── internal/
│   ├── handlers/       # HTTP request handlers
│   ├── middleware/     # Authentication, logging
│   ├── models/         # Data models
│   └── repository/     # Database layer
├── migrations/         # SQL schema migrations
├── docker-compose.yml  # Service orchestration
├── Dockerfile         # API service container
└── .env.example       # Environment template
```

## Security Considerations

1. **API Key Protection:** Never commit `.env` to version control. Rotate `API_KEY` regularly.
2. **Database Credentials:** Use strong passwords and restrict database access to localhost.
3. **TLS/HTTPS:** All external traffic is encrypted via Caddy's automatic HTTPS.
4. **WAF:** Coraza WAF is configured in detection mode; review logs and tune rules as needed.
5. **Network Isolation:** API service binds to `127.0.0.1:8090`, not exposed to the internet.

## License

MIT License - see [LICENSE](LICENSE) for details. This is a proof-of-concept project; use freely, no warranty provided.
