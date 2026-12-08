# Tasks

## PR 1 — Foundation, OAuth 2.1, Streamable HTTP, and system tools
- [x] Add `github.com/modelcontextprotocol/go-sdk` and migration `migrations/0021-mcp-oauth.sql`.
- [x] Add `SUBGEN_MCP_*` and `SUBGEN_TRUSTED_PROXIES` bootstrap config fields and validation.
- [x] Implement `internal/entity/oauth.go`, `internal/repository/oauth/`, and `internal/repository/status/` with integration tests.
- [x] Implement `internal/service/oauth/` (HKDF, credential epoch, DCR, PKCE S256, RFC 8707, rotation + reuse detection, static bearer) with unit tests.
- [x] Implement `internal/mcp/oauthhttp/` (RFC 9728/8414/7591/7009, Double-Submit CSRF consent HTML, rate limiting) with unit tests.
- [x] Implement `internal/mcp/server/` (Stateless Streamable HTTP, Origin/Host/body guards, scope enforcement, slog audit) and `internal/mcp/tools/system/` (`get_status`).
- [x] Add admin OAuth session list/revoke endpoints (`/admin/api/mcp/sessions*`) and `cmd/subctl` flags.
- [x] Wire MCP into `cmd/service/main.go` and add black-box OAuth/MCP `apitest/mcp/`.

## PR 2 — Node token hardening, visible Hysteria2 UI/API, and node MCP tools
- [x] Harden `internal/service/nodes` (`ImportVLESS`, `Save`, `PanelBasePath`, `obfs-password` reserved key) and disable redirects in `internal/clients/xui`.
- [x] Expose Hysteria2 `password` and `obfsPassword` in `GET /admin/api/nodes` and the admin node editor UI.
- [x] Add `xuipanel.CheckVersion` and cache cap, `repository/nodes` helpers, and `internal/mcp/tools/nodes/` (6 tools) + tests.

## PR 3 — Subscription sanitization, fleet guards, and user/subscription MCP tools
- [x] Bound and sanitize `User-Agent` and `X-HWID` on `/sub`, add `singleflight` and refresh cooldown to `service/fleet`.
- [x] Add `repository/users` helpers and `internal/mcp/tools/users/` (7 tools) + `internal/mcp/tools/subscriptions/` (8 tools) + tests.

## PR 4 — Ruleset SSRF/OOM hardening, `mihomocfg`, Mihomo/mirror MCP tools, docs and deploy
- [x] Add connect-time SSRF guard and streaming/size bounds to `service/ruleset`, plus `InspectMirrors` and `Refresh`.
- [x] Add URL validation, rule nesting depth limit, and `base_yaml` size limit to `internal/mihomo`.
- [x] Extract `internal/service/mihomocfg` and implement `internal/mcp/tools/mihomo/` (8 tools) and `internal/mcp/tools/mirrors/` (3 tools) + tests.
- [x] Update `docker-compose.prod.yml`, `.github/workflows/deploy.yml`, `.env.example`, `docs/subgen.md`, `README.md`, `CHANGELOG.md`, and archive OpenSpec.
