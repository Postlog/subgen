# Design

## Context

`subgen` runs on a 376 MB RAM host without swap and manages live 3x-ui panels and Mihomo subscriptions. Supporting Claude Code, Codex CLI, Antigravity (`agy`), and Gemini Web Connector requires the MCP Streamable HTTP transport over HTTPS and OAuth 2.1 with PKCE S256, RFC 9728/8414 discovery, RFC 7591 Dynamic Client Registration (DCR), and rotating refresh tokens (Gemini Web Connector does not accept static bearer tokens).

## Considered Options

1. **External standalone MCP proxy calling `/admin/api/*`** — cannot access internal diagnostics (`probe_node`, `render_user_subscription` without recording fetches, `get_fleet_snapshot`, `list_mirrored_providers`, `refresh_rule_mirrors`) without duplicating REST endpoints and requires managing a second container and secret store.
2. **Embedded MCP server in `cmd/service` with raw `call_endpoint` fallback** — exposes a bypass around scoped tool authorization and path-normalization risks in `ogen`.
3. **Embedded stateless MCP server in `cmd/service` with 33 typed scoped tools and built-in OAuth 2.1 AS (Chosen)** — sits directly above existing services and repositories following `AGENTS.md`, requires no external IdP, survives container restarts without dropping client sessions, and enforces least privilege per tool.

## Decision

- **Transport:** Mount `/mcp` using `mcp.NewStreamableHTTPHandler` with `Stateless: true` on the stdlib `http.ServeMux` alongside `/admin/static/` and the root `ogen` server. Reject `GET /mcp` with `405 Method Not Allowed`, validate `Origin` (returning `403` on disallowed origins) and `Host`, cap request bodies via `http.MaxBytesReader`, and enforce a concurrency semaphore.
- **Auth:** Implement a self-contained OAuth 2.1 Authorization Server (`internal/repository/oauth`, `internal/service/oauth`, `internal/mcp/oauthhttp`) plus optional static `SUBGEN_MCP_TOKEN` (`len >= 32`). Derive signing keys via `crypto/hkdf` from `SUBGEN_MCP_OAUTH_SECRET` (fallback `SUBGEN_SECRET`). Bind every token to a fingerprint of `(adminUser, adminPassword)` so password rotation invalidates all sessions immediately. Store only SHA-256 hashes of client secrets, codes, and refresh tokens. Protect `/oauth/authorize` with a double-submit `SameSite=Strict; HttpOnly` CSRF cookie, `html/template`, `Referrer-Policy: no-referrer`, and per-IP/global rate limiting. Evict unconfirmed DCR clients after 30 minutes or LRU at cap 200 to prevent registration DoS.
- **Scopes & Audit:** Enforce three hierarchical scopes (`mcp:read`, `mcp:write`, `mcp:admin`) with consent checkboxes defaulting to `mcp:read` and a server ceiling `SUBGEN_MCP_MAX_SCOPE`. Emit structured `slog` audit records (without secrets) for every tool invocation and OAuth event. Provide session listing/revocation via `/admin/api/mcp/sessions` and `cmd/subctl`.
- **Secret boundary:** Treat server credentials (`SUBGEN_SECRET`, `SUBGEN_ADMIN_PASSWORD`, `SUBGEN_MCP_*`, `nodes.token`) as strictly write-only/never-exposed. Treat client-facing YAML parameters (Hysteria2 `password`/`obfs_password`, rendered Mihomo YAML, subscription links) as non-secret operational values, updating `GET /admin/api/nodes` and the admin UI accordingly. Fix `ImportVLESS` and `nodes.Save` so a stored 3x-ui token can never be replayed to a changed panel URL or path.
- **SSRF & OOM hardening:** Add connect-time non-public IP blocking (`safeDialContext`) and bounded redirect validation to `ruleset.Checker` and `ruleset.Mirror`, cap downloads (`32 MiB`) and YAML validation (`8 MiB`), sanitize `User-Agent` (<= 256 B) and `X-HWID` (<= 128 B) on `/sub`, coalesce `fleet.Fleet` via `singleflight`, add a 5s cooldown for client-triggered observation refreshes, bound Mihomo rule nesting depth (<= 8) and `base_yaml` size (<= 256 KB), and set `GOMEMLIMIT=256MiB`.

## Consequences

- `subgen` gains full MCP support across CLI and cloud web clients with zero external IdP dependencies and minimal memory overhead.
- Existing deployments keep MCP disabled by default (`SUBGEN_MCP_ENABLED=false`).
- Cloud connectors such as Gemini Web require exposing `SUBGEN_PUBLIC_BASE` on standard HTTPS port `443` (recommended via reverse proxy to `127.0.0.1:2097` with `SUBGEN_TRUSTED_PROXIES`).
