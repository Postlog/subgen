# mcp Specification

## Purpose
Built-in stateless Streamable HTTP MCP server (`/mcp`) and OAuth 2.1 Authorization Server for administering `subgen` safely from LLM clients (Claude Code, Codex CLI, Antigravity, Gemini Web Connector).
## Requirements
### Requirement: Built-in stateless Streamable HTTP MCP endpoint

When `SUBGEN_MCP_ENABLED` is true, `subgen` SHALL expose a stateless Streamable HTTP MCP server at `/mcp` requiring Bearer authentication, Origin and Host validation, request body limits, and structured audit logging. When `SUBGEN_MCP_ENABLED` is false, `/mcp`, `/.well-known/oauth-*`, and `/oauth/*` MUST NOT be registered.

#### Scenario: Unauthenticated request receives RFC 9728 challenge

- **WHEN** a client sends a request to `/mcp` without a valid Bearer token
- **THEN** the server responds with HTTP `401` and a `WWW-Authenticate: Bearer` header referencing `/.well-known/oauth-protected-resource/mcp`

#### Scenario: Disallowed Origin is rejected

- **WHEN** a request to `/mcp` includes an `Origin` header that does not match `SUBGEN_PUBLIC_BASE` or `SUBGEN_MCP_ALLOWED_ORIGINS`
- **THEN** the server responds with HTTP `403` before invoking the MCP handler

#### Scenario: Stateless transport rejects server-push GET

- **WHEN** a client sends `GET /mcp` with a valid Bearer token
- **THEN** the server responds with HTTP `405`

### Requirement: Built-in OAuth 2.1 Authorization Server and static Bearer token

When MCP is enabled, `subgen` SHALL serve RFC 9728 Protected Resource Metadata, RFC 8414 Authorization Server Metadata, RFC 7591 Dynamic Client Registration (when `SUBGEN_MCP_DCR_ENABLED` is true), an admin-authenticated `/oauth/authorize` consent flow protected by double-submit CSRF and rate limiting, PKCE S256 token issuance with RFC 8707 resource binding and rotating refresh tokens at `/oauth/token`, and authenticated revocation at `/oauth/revoke`. An optional static `SUBGEN_MCP_TOKEN` of at least 32 characters SHALL also be accepted as a Bearer token.

#### Scenario: Complete OAuth 2.1 flow with PKCE and rotation

- **WHEN** an MCP client registers via `/oauth/register`, obtains an authorization code via admin consent on `/oauth/authorize`, exchanges the code with a matching PKCE S256 verifier on `/oauth/token`, and refreshes the session
- **THEN** `/oauth/token` returns an access token and a rotated refresh token, and `/mcp` accepts the access token for tools within the granted scope
- **AND** replaying an already-rotated refresh token or an already-used authorization code revokes the entire token family

#### Scenario: Admin password rotation invalidates OAuth tokens

- **WHEN** `SUBGEN_ADMIN_PASSWORD` changes and the service restarts
- **THEN** all previously issued OAuth access and refresh tokens are rejected

#### Scenario: Scoped tool enforcement and session revocation

- **WHEN** a client holds a token granted `mcp:read`
- **THEN** read tools succeed while `mcp:write` and `mcp:admin` tools return a structured `forbidden` MCP tool error
- **AND** an administrator can list and revoke active OAuth sessions via `/admin/api/mcp/sessions` or `cmd/subctl`

### Requirement: Typed MCP tools and server-secret protection

The MCP server SHALL expose 39 typed `subgen_*`-prefixed tools covering status, nodes, outbound proxies, users, subscriptions (including delivered-digest freshness, non-recording main YAML, live proxy-provider, and authored classical rule-provider rendering), Mihomo configs, and rule-provider mirrors without exposing a raw HTTP proxy tool. Server credentials (`SUBGEN_SECRET`, `SUBGEN_ADMIN_PASSWORD`, `SUBGEN_MCP_*`, and 3x-ui `nodes.token`) MUST never be returned by any MCP tool or forwarded to a modified panel URL; outbound proxy passwords MUST be omitted by default and only revealed by `subgen_list_proxies(show_password=true)` under `mcp:admin` scope.

#### Scenario: Node token cannot be exfiltrated via URL change

- **WHEN** an existing node is updated or imported with an empty `token` and a different `panel_base_url` or `panel_base_path`
- **THEN** the service rejects the request without sending the stored 3x-ui Bearer token to the new destination

#### Scenario: Rule-provider SSRF and memory limits

- **WHEN** a rule-provider check or mirror refresh targets a loopback, private, link-local, or non-global IP address
- **THEN** the connection is rejected at dial time before sending HTTP data

