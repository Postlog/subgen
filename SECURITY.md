# Security Policy

## Reporting a Vulnerability

Please **do not** open a public GitHub Issue for security vulnerabilities.

Instead, report vulnerabilities privately through **[GitHub Security Advisories](https://github.com/Postlog/subgen/security/advisories/new)** on this repository. Include:

- A clear description of the issue and potential impact.
- Reproduction steps or a minimal proof of concept.
- The affected commit or deployment configuration (e.g. MCP enabled, reverse proxy setup).

Reports are acknowledged as quickly as possible and fixes are coordinated before public disclosure.

## Security Model & Guarantees

`subgen` is designed to run on public-facing VPS nodes serving real subscribers:

- **Tokenized subscription URLs:** Subscriber links use `token = HMAC-SHA256(SUBGEN_SECRET, subId)`. Proxy UUIDs never appear in subscription URLs.
- **Write-only server secrets:** `SUBGEN_SECRET`, `SUBGEN_ADMIN_PASSWORD`, `SUBGEN_MCP_TOKEN`, OAuth signing/client secrets, and 3x-ui panel API tokens (`nodes.token`) are never returned by any REST, UI, or MCP endpoint. Outbound proxy passwords remain masked unless explicitly revealed by an authenticated admin (`mcp:admin` on MCP).
- **MCP & OAuth 2.1:** The `/mcp` endpoint is disabled by default (`SUBGEN_MCP_ENABLED=false`). When enabled, it enforces hierarchical scopes (`mcp:read` < `mcp:write` < `mcp:admin`), PKCE `S256`, Double-Submit CSRF consent (defaulting to `mcp:read` only), rotating refresh tokens with reuse detection, and instant session revocation.
- **Outbound SSRF & redirect protection:** External rule-provider checks and mirrors enforce connect-time public-IP SSRF checks and streaming memory caps; the 3x-ui HTTP client disables redirects and never forwards stored panel tokens to modified URLs.
- **Distroless non-root runtime:** Production container images run as a static non-root binary (`uid 65532`) with no shell.

## Operator Best Practices

- Generate `SUBGEN_SECRET` with at least 32 bytes of entropy (`openssl rand -hex 32`) and never commit `.env` or `db/` to git.
- Serve `/admin`, `/sub`, and `/mcp` over HTTPS (native TLS or a reverse proxy with `SUBGEN_TRUSTED_PROXIES` configured explicitly).
- Cap `SUBGEN_MCP_MAX_SCOPE` to `mcp:read` or `mcp:write` if your AI agents do not need node or proxy administration.
- Rotate `SUBGEN_ADMIN_PASSWORD` to immediately invalidate all active MCP OAuth tokens if compromised.
