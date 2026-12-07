# Add built-in MCP server with OAuth 2.1 and security hardening

## Why

Operators managing a fleet of 3x-ui panels and Mihomo subscriptions through `subgen` want AI coding and chat clients (Claude Code, Codex CLI, Antigravity, and Gemini Web Connector) to inspect fleet state, render subscriptions, diagnose panel drift, and manage nodes, users, devices, Mihomo routing configs, and rule-provider mirrors safely without exposing server-only secrets.

## What Changes

- Embed a stateless Streamable HTTP MCP server (`/mcp`) in `cmd/service` gated by `SUBGEN_MCP_ENABLED` (default `false`), using `github.com/modelcontextprotocol/go-sdk`.
- Add a built-in OAuth 2.1 Authorization Server (`/.well-known/oauth-protected-resource`, `/.well-known/oauth-protected-resource/mcp`, `/.well-known/oauth-authorization-server`, `/oauth/register`, `/oauth/authorize`, `/oauth/token`, `/oauth/revoke`) with PKCE S256, RFC 8707 resource binding, rotating refresh tokens with reuse detection, HKDF key derivation, admin credential epoch binding, double-submit CSRF protection, per-IP/global rate limiting, and three hierarchical scopes (`mcp:read`, `mcp:write`, `mcp:admin`), alongside an optional static `SUBGEN_MCP_TOKEN` (>= 32 chars).
- Expose active OAuth session inspection and revocation via admin API (`/admin/api/mcp/sessions`, `/admin/api/mcp/sessions/revoke`) and `cmd/subctl`.
- Register 33 typed MCP tools across 6 domain groups (system, nodes, users, subscriptions, mihomo config, rule-provider mirrors), with no raw HTTP escape hatch.
- Harden core services shared with REST and MCP: prevent write-only 3x-ui Bearer token exfiltration on panel URL changes (`ImportVLESS`, `Save`), disable redirects in `clients/xui`, validate `PanelBasePath`, expose client-facing Hysteria2 passwords in `GET /admin/api/nodes` and the admin UI as normal fields (keeping only 3x-ui tokens write-only), sanitize `User-Agent`/`X-HWID` lengths on `/sub`, add connect-time SSRF protection and streaming/size bounds to `ruleset.Checker` and `ruleset.Mirror`, bound rule nesting depth and `base_yaml` size, and set `GOMEMLIMIT=256MiB`.

## Impact

- New migration `migrations/0021-mcp-oauth.sql` adds `mcp_oauth_clients`, `mcp_oauth_codes`, and `mcp_oauth_tokens`.
- Existing deployments remain unchanged until `SUBGEN_MCP_ENABLED=true` is configured.
- Admin UI and `GET /admin/api/nodes` return Hysteria2 `password` and `obfsPassword` openly because those values are already delivered in every subscriber YAML.
