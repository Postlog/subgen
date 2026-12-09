# Built-in MCP Server & OAuth 2.1

When `SUBGEN_MCP_ENABLED=true`, `subgen` exposes a stateless **Streamable HTTP** [Model Context Protocol (MCP)](https://modelcontextprotocol.io/) server at `/mcp` alongside a built-in **OAuth 2.1 Authorization Server**.

This lets AI agents (Claude Code, Codex CLI, Antigravity, Gemini Web Connector, or any Streamable HTTP MCP client) inspect and operate your entire `3x-ui` & `mihomo` fleet safely — with no sidecar process, no third-party identity provider, and no static API keys required.

## Capabilities (39 Typed Tools)

All tools follow structured input/output schemas and return typed error envelopes (`ToolError`):

| Domain | Count | Scopes | Tools |
| --- | :---: | --- | --- |
| **Mihomo Config** | 8 | `read` / `write` | `subgen_get_mihomo_schema`, `subgen_list_mihomo_custom_configs`, `subgen_get_mihomo_config`, `subgen_validate_mihomo_config`, `subgen_save_mihomo_config`, `subgen_patch_mihomo_config`, `subgen_create_mihomo_custom_config`, `subgen_delete_mihomo_custom_config` |
| **Users & Provisioning** | 7 | `read` / `write` | `subgen_list_users`, `subgen_get_user`, `subgen_get_users_live`, `subgen_create_user`, `subgen_edit_user`, `subgen_delete_user`, `subgen_recreate_user` |
| **Subscriptions & Devices** | 10 | `read` / `write` | `subgen_list_user_subscription_clients`, `subgen_delete_user_subscription_client`, `subgen_clear_user_subscription_clients`, `subgen_list_user_device_names`, `subgen_save_user_device_name`, `subgen_delete_user_device_name`, `subgen_render_user_subscription`, `subgen_render_user_proxy_provider`, `subgen_render_user_rule_provider`, `subgen_get_fleet_snapshot` |
| **Nodes & 3x-ui Fleet** | 6 | `read` / `admin` | `subgen_list_nodes`, `subgen_get_node`, `subgen_save_node`, `subgen_delete_node`, `subgen_import_node_vless`, `subgen_probe_node` |
| **Outbound Proxies** | 4 | `read` / `admin` | `subgen_list_proxies`, `subgen_save_proxy`, `subgen_delete_proxy`, `subgen_test_proxy` |
| **Rule Mirrors** | 3 | `read` / `write` | `subgen_list_mirrored_providers`, `subgen_check_rule_provider`, `subgen_refresh_rule_mirrors` |
| **System** | 1 | `read` | `subgen_get_status` |

## Security & Scopes

- **Disabled by default:** When `SUBGEN_MCP_ENABLED=false` (default), `/mcp`, `/.well-known/oauth-*`, and `/oauth/*` return `404`.
- **Hierarchical scopes:** `mcp:read` < `mcp:write` < `mcp:admin`, capped globally by `SUBGEN_MCP_MAX_SCOPE`. The `/oauth/authorize` consent screen pre-checks only `mcp:read` by default.
- **Server secrets never leave the server:** `SUBGEN_SECRET`, `SUBGEN_ADMIN_PASSWORD`, `SUBGEN_MCP_TOKEN`, `SUBGEN_MCP_OAUTH_SECRET`, `SUBGEN_MCP_OAUTH_CLIENT_SECRET`, and 3x-ui panel API tokens (`nodes.token`) are write-only and never returned by any REST, UI, or MCP endpoint. Outbound proxy passwords are omitted by default and revealed only on explicit `subgen_list_proxies(show_password=true)` under `mcp:admin`.
- **OAuth 2.1 Authorization Server:**
  - Protected resource metadata (RFC 9728): `/.well-known/oauth-protected-resource/mcp`
  - Authorization server metadata (RFC 8414): `/.well-known/oauth-authorization-server`
  - Optional Dynamic Client Registration (RFC 7591): `/oauth/register` (`SUBGEN_MCP_DCR_ENABLED=true`)
  - Double-Submit CSRF consent screen: `/oauth/authorize`
  - PKCE `S256` + RFC 8707 `resource` binding + rotating refresh tokens with reuse detection: `/oauth/token`
  - Token revocation (RFC 7009): `/oauth/revoke`
  - Rotating `SUBGEN_ADMIN_PASSWORD` immediately invalidates all issued OAuth access and refresh tokens.

## Environment Variables

| Variable | Default | Purpose |
| --- | --- | --- |
| `SUBGEN_MCP_ENABLED` | `false` | Enable `/mcp` and OAuth 2.1 endpoints. Requires a valid `SUBGEN_PUBLIC_BASE`. |
| `SUBGEN_MCP_MAX_SCOPE` | `mcp:admin` | Maximum scope any token may hold (`mcp:read` \| `mcp:write` \| `mcp:admin`). |
| `SUBGEN_MCP_TOKEN` | — | Optional static Bearer token (`>= 32` chars, e.g. `openssl rand -hex 32`) for CLI/CI clients. |
| `SUBGEN_MCP_OAUTH_SECRET` | `SUBGEN_SECRET` | Optional dedicated signing secret for OAuth access & CSRF tokens. |
| `SUBGEN_MCP_DCR_ENABLED` | `true` | Allow RFC 7591 Dynamic Client Registration at `/oauth/register`. |
| `SUBGEN_MCP_ALLOWED_ORIGINS` | — | Optional comma-separated extra browser `Origin` values allowed on `/mcp`. |
| `SUBGEN_MCP_OAUTH_CLIENT_ID` | — | Optional static pre-registered OAuth client ID (requires secret and redirect URIs). |
| `SUBGEN_MCP_OAUTH_CLIENT_SECRET` | — | Static pre-registered OAuth client secret. |
| `SUBGEN_MCP_OAUTH_REDIRECT_URIS` | — | Comma-separated redirect URIs for the pre-registered OAuth client. |

## Connecting MCP Clients

For remote OAuth clients (especially **Gemini Web Connector**), expose `subgen` over public HTTPS on port `443` with a trusted CA certificate — for example behind Caddy or Nginx forwarding `https://sub.example.com` to `http://127.0.0.1:2097` (set `SUBGEN_TRUSTED_PROXIES=127.0.0.1/32` for bare-metal or the Docker bridge CIDR such as `172.16.0.0/12` when running `subgen` in Docker — see [`docs/deployment.md`](deployment.md#option-1-behind-caddy-recommended)).

### Claude Code

Interactive OAuth 2.1 (recommended):
```sh
claude mcp add --transport http subgen https://sub.example.com/mcp
```

Static Bearer token:
```sh
claude mcp add --transport http subgen https://sub.example.com/mcp \
  --header "Authorization: Bearer $SUBGEN_MCP_TOKEN"
```

### Codex CLI

Add to `~/.codex/config.toml`:
```toml
[mcp_servers.subgen]
url = "https://sub.example.com/mcp"
# Omit to authenticate interactively via `codex mcp login subgen` (OAuth 2.1):
# bearer_token_env_var = "SUBGEN_MCP_TOKEN"
```

### Antigravity (`agy`)

```json
{
  "mcpServers": {
    "subgen": {
      "url": "https://sub.example.com/mcp"
    }
  }
}
```
Omit `headers` to authenticate interactively via OAuth 2.1 discovery + DCR + PKCE, or add `"headers": {"Authorization": "Bearer YOUR_SUBGEN_MCP_TOKEN"}` for static Bearer auth.

### Gemini Web Connector

Add a custom MCP connector with URL `https://sub.example.com/mcp`. Gemini discovers RFC 9728 / RFC 8414 endpoints and authenticates via DCR (or pre-registered `SUBGEN_MCP_OAUTH_CLIENT_ID` / `SUBGEN_MCP_OAUTH_CLIENT_SECRET` / `SUBGEN_MCP_OAUTH_REDIRECT_URIS`).

## Session Management

Inspect and revoke active MCP OAuth session families via the Admin API (`GET /admin/api/mcp/sessions`, `POST /admin/api/mcp/sessions/revoke`) or the CLI:

```sh
go run ./cmd/subctl -mcp-sessions
go run ./cmd/subctl -revoke-mcp-session <family_id|all>
```
