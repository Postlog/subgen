# Deployment & Operations Guide

`subgen` compiles to a single pure-Go static binary (embedded Vue 3 SPA, CGO-free SQLite via `modernc.org/sqlite`) and ships as a distroless, non-root (`uid 65532`) container image.

## Docker Compose (Recommended)

`docker-compose.yml` + `compose.cron.yml` run three coordinated services against a shared `./db` directory:

1. **`migrate`** (one-shot): applies pending forward-only SQLite migrations (`migrations/NNNN-*.sql`) before anything else starts.
2. **`subgen`** (long-lived): serves `/admin`, `/sub/*`, `/rules/*`, and optionally `/mcp`.
3. **`cron`** (long-lived): runs `/app/crons/refresh-rules` every 5 minutes to refresh missing or expired mirrored rule-providers into `./db/rulesets/`.

```sh
cp .env.example .env
# Edit .env: set SUBGEN_SECRET (openssl rand -hex 32), SUBGEN_ADMIN_PASSWORD,
# SUBGEN_LISTEN=0.0.0.0:2097, and SUBGEN_PUBLIC_BASE=https://sub.example.com

mkdir -p db && sudo chown -R 65532:65532 db
docker compose -f docker-compose.yml -f compose.cron.yml up -d --build
```

Inspect or trigger the rule-mirror cron job manually:

```sh
docker compose -f docker-compose.yml -f compose.cron.yml logs cron
docker compose -f docker-compose.yml -f compose.cron.yml exec cron /app/crons/refresh-rules
```

## Reverse Proxy & TLS

You can terminate TLS either natively in `subgen` or behind a reverse proxy (recommended when running on standard port `443` alongside other services, or when connecting **Gemini Web Connector** to `/mcp`).

### Option 1: Behind Caddy (recommended)

```caddyfile
sub.example.com {
    reverse_proxy 127.0.0.1:2097
}
```

**When running `subgen` in Docker Compose** with Caddy on the host:
- Bind the published port to loopback only (`"127.0.0.1:2097:2097"` in `docker-compose.yml`) so plain HTTP is not exposed directly to the internet.
- Keep `SUBGEN_LISTEN=0.0.0.0:2097` inside the container so Docker port forwarding can reach it, and trust the Docker bridge subnet (or your proxy container's network CIDR) in `SUBGEN_TRUSTED_PROXIES`:

```env
SUBGEN_LISTEN=0.0.0.0:2097
SUBGEN_PUBLIC_BASE=https://sub.example.com
SUBGEN_TRUSTED_PROXIES=172.16.0.0/12
SUBGEN_TLS_CERT=
SUBGEN_TLS_KEY=
```

**When running `subgen` directly on the host (bare-metal Go binary):**

```env
SUBGEN_LISTEN=127.0.0.1:2097
SUBGEN_PUBLIC_BASE=https://sub.example.com
SUBGEN_TRUSTED_PROXIES=127.0.0.1/32
SUBGEN_TLS_CERT=
SUBGEN_TLS_KEY=
```

### Option 2: Native TLS

Mount your certificate directory read-only into the container (ensuring `uid 65532` can read the cert/key) and point `SUBGEN_TLS_CERT` and `SUBGEN_TLS_KEY` at the mounted paths (e.g. `/certs/fullchain.pem` and `/certs/privkey.pem`). `internal/cert` watches the files and reloads certificates automatically on renewal without restarting `subgen`.

## Persistence, Backups & Secret Rotation

- **State layout:** All operational data lives in `db/subgen.db` (plus WAL files) and mirrored rulesets live next to it in `db/rulesets/`. Both persist across container rebuilds and deploys.
- **Hot backups:** Use SQLite's online backup API rather than copying raw files while the server is writing:
  ```sh
  sqlite3 db/subgen.db ".backup db/subgen-backup.db"
  ```
- **Rotating `SUBGEN_ADMIN_PASSWORD`:** Update `.env` and restart `subgen`. Existing MCP OAuth access/refresh tokens are invalidated immediately.
- **Rotating `SUBGEN_SECRET`:** Invalidates all admin sessions and changes every subscriber's HMAC subscription URL (requires re-distributing links and updating indexed token digests).

## Rule Mirror Storage

- The API serves existing mirrored files from `db/rulesets/` at any age, including during upstream outages.
- A missing file triggers an immediate initial fetch on first client request; the 5-minute `cron` container handles scheduled refreshes thereafter.
- Both containers must share `db/` on a local filesystem that supports advisory file locks and atomic renames (standard host bind-mount).

## GitHub Actions Deploy Workflow

This repository includes a manual deployment workflow ([`.github/workflows/deploy.yml`](../.github/workflows/deploy.yml)) designed for low-RAM VPS hosts where building Go binaries on-node is impractical:

1. Runs lint, unit tests, SQLite integration tests, and black-box `apitest` suites as a deploy gate.
2. Builds `linux/amd64` images (`migrate`, `subgen`, `cron`) on the GitHub runner.
3. Streams images over SSH (`docker save | ssh | docker load`), renders `.env` from GitHub Environment secrets/variables, ships `docker-compose.prod.yml` and `compose.cron.yml`.
4. Stops previous containers, runs `migrate`, starts `subgen` + `cron`, and verifies `/healthz`.

```sh
gh workflow run deploy.yml -f ref=main
```

## CLI Diagnostics (`subctl`)

Run from a Go checkout pointing at the target `db/subgen.db` (note: `subctl` is a developer/operator CLI and is not bundled inside the minimal distroless runtime container; active MCP sessions can also be inspected and revoked via the Admin HTTP API `GET /admin/api/mcp/sessions` and `POST /admin/api/mcp/sessions/revoke`):

```sh
go run ./cmd/subctl -dump-fleet                     # print every subId, token, and proxy
go run ./cmd/subctl -print <subId>                  # render one subscriber's YAML to stdout
go run ./cmd/subctl -mcp-sessions                   # list active MCP OAuth sessions
go run ./cmd/subctl -revoke-mcp-session <id|all>    # revoke one or all MCP OAuth sessions
```
