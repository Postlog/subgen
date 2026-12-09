<div align="center">

<h1>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="internal/handlers/web/static/logo.svg">
    <source media="(prefers-color-scheme: light)" srcset="docs/img/logo-light.svg">
    <img alt="subgen" src="internal/handlers/web/static/logo.svg" height="52">
  </picture>
</h1>

**Turn your [3x-ui](https://github.com/MHSanaei/3x-ui) fleet into a full [mihomo](https://github.com/MetaCubeX/mihomo) (Clash.Meta) subscription platform.**  
Visual routing, live providers, user & device tracking, and built-in MCP AI control — in one self-hosted binary.

[**Quick Start (60s)**](#quick-start) · [**AI / MCP**](#operate-your-fleet-with-ai-built-in-mcp-server) · [Why subgen?](#why-subgen) · [UI Tour](#ui-tour) · [Docs](#documentation)

</div>

<table>
  <tr>
    <td width="50%" valign="top">
      <h4>🎛️ Visual Routing Builder</h4>
      <em>Drag-and-drop proxy-groups and nested <code>AND</code>/<code>OR</code>/<code>NOT</code> rules — no hand-written YAML.</em>
    </td>
    <td width="50%" valign="top">
      <h4>🌐 Multi-Panel 3x-ui Fleet</h4>
      <em>Unite all your 3x-ui panels into one subscription link with one-click user provisioning.</em>
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <h4>📊 Users, Traffic &amp; Devices</h4>
      <em>Live panel traffic, named client devices (<code>X-HWID</code>), and instant alerts for outdated configs.</em>
    </td>
    <td width="50%" valign="top">
      <h4>⚡ Live Proxy &amp; Rule Providers</h4>
      <em>Push node and rule updates automatically. Mirror blocked rulesets or author your own lists.</em>
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <h4>🤖 Built-in MCP Server</h4>
      <em>Manage your whole fleet from Claude Code, Codex, Antigravity, or Gemini via 39 scoped tools.</em>
    </td>
    <td width="50%" valign="top">
      <h4>📦 Single Binary, 60s Tryout</h4>
      <em>Pure-Go SQLite and embedded dark UI. Boot empty and try the routing builder with no 3x-ui.</em>
    </td>
  </tr>
</table>

![subgen admin panel tour — routing builder, rules, users, devices, fleet, and outbound proxies](docs/img/hero_tour.webp)

<p align="center"><a href="#ui-tour"><strong>Full UI tour ↓</strong></a></p>

---

## Why subgen?

3x-ui's built-in Clash subscription only outputs a **flat `proxies:` list** — no proxy-groups, no routing rules, no rule-providers, and no multi-panel aggregation. Unlike stateless format converters such as **subconverter** or **Sub-Store**, `subgen` also owns multi-panel user provisioning, typed referentially safe routing, mirrored/authored rule-providers, and per-device freshness tracking in one binary.

| | Plain 3x-ui subscription | **subgen** |
| --- | --- | --- |
| **Routing UX** | Flat proxy list only | Visual `proxy-groups`, logical `AND`/`OR`/`NOT` rules, UDP guards & `rule-providers` |
| **Multi-node fleet** | Separate link per panel | One link spanning all your 3x-ui panels + L4 SNI `public_port` overrides |
| **Per-user access** | Manual templates per user | Typed `PolicyRef` drops unreachable inbounds automatically; optional per-user custom configs |
| **Blocked rulesets** | Clients fail when GitHub is unreachable | Built-in mirror + 5-min cron + stale-while-outage serving + dynamic outbound proxies |
| **Client setup & tracking** | Raw URLs exposing UUIDs | HMAC-SHA256 URLs + `clashmi://` deeplinks + named devices (`X-HWID`) & freshness digest |
| **Operations** | Click across every panel | One dark SPA + live panel traffic + **39-tool MCP server** |

### Works With

| Layer | Supported |
| --- | --- |
| **Panels** | [`MHSanaei/3x-ui`](https://github.com/MHSanaei/3x-ui) `>= 3.1.0` over Bearer API (mixed panel versions across any number of nodes) |
| **Protocols** | **VLESS** (REALITY + `X25519MLKEM768`, XHTTP, WS, gRPC, TCP, L4 SNI `public_port`, per-inbound UDP policy) · **Hysteria2** (obfs, brutal bandwidth) |
| **Mihomo Clients** | **ClashMi** (one-tap `clashmi://` deeplink + `X-HWID`), **Clash Verge Rev**, **FlClash**, **Mihomo Party**, or any `mihomo` / Clash.Meta client |
| **AI / MCP Clients** | **Claude Code**, **Codex CLI**, **Antigravity (`agy`)**, **Gemini Web Connector**, or any Streamable HTTP + OAuth 2.1 MCP client |

---

## Operate Your Fleet with AI (Built-in MCP Server)

Set `SUBGEN_MCP_ENABLED=true` to expose a stateless **Streamable HTTP** MCP server at `/mcp` with **39 typed, scoped tools** and a built-in **OAuth 2.1 Authorization Server** — no sidecar, no third-party IdP, no static API keys required.

### What you can ask your AI

> *"Create user `anna` on all EU REALITY inbounds and return her ClashMi install link."*
>
> *"Which subscribers have outdated devices right now, and which config revision are they stuck on?"*
>
> *"Add `openai.com` to `🚀 Proxy`, validate the Mihomo config, and preview the rendered YAML for `alex` without recording a fetch."*
>
> *"Add a SOCKS5 outbound proxy, test its reachability, and attach it to the `streaming` rule mirror."*

### Tool Surface (39 Tools Across 7 Domains)

| Domain | Tools | Scopes | Capabilities |
| --- | :---: | --- | --- |
| **Mihomo Config** | 8 | `read` / `write` | Read schema, validate, patch/save base & per-user custom configs |
| **Users & Provisioning** | 7 | `read` / `write` | List/get users, live panel traffic, create/edit/recreate/delete across panels |
| **Subscriptions & Devices** | 10 | `read` / `write` | Client freshness, HWID device naming, non-recording YAML & provider rendering, fleet snapshot |
| **Nodes & 3x-ui Fleet** | 6 | `read` / `admin` | List/get/probe panels, save/delete nodes, live VLESS inbound import |
| **Outbound Proxies** | 4 | `read` / `admin` | List/save/delete/test SOCKS5 & HTTP proxies and panel/mirror bindings |
| **Rule Mirrors** | 3 | `read` / `write` | List mirrored providers, probe upstream URL/format, trigger mirror refresh |
| **System** | 1 | `read` | Service health, capabilities, and supported subscription engines |

<details>
<summary>View all 39 <code>subgen_*</code> tools</summary>

- **Mihomo Config:** `subgen_get_mihomo_schema`, `subgen_list_mihomo_custom_configs`, `subgen_get_mihomo_config`, `subgen_validate_mihomo_config`, `subgen_save_mihomo_config`, `subgen_patch_mihomo_config`, `subgen_create_mihomo_custom_config`, `subgen_delete_mihomo_custom_config`
- **Users:** `subgen_list_users`, `subgen_get_user`, `subgen_get_users_live`, `subgen_create_user`, `subgen_edit_user`, `subgen_delete_user`, `subgen_recreate_user`
- **Subscriptions & Rendering:** `subgen_list_user_subscription_clients`, `subgen_delete_user_subscription_client`, `subgen_clear_user_subscription_clients`, `subgen_list_user_device_names`, `subgen_save_user_device_name`, `subgen_delete_user_device_name`, `subgen_render_user_subscription`, `subgen_render_user_proxy_provider`, `subgen_render_user_rule_provider`, `subgen_get_fleet_snapshot`
- **Nodes:** `subgen_list_nodes`, `subgen_get_node`, `subgen_save_node`, `subgen_delete_node`, `subgen_import_node_vless`, `subgen_probe_node`
- **Outbound Proxies:** `subgen_list_proxies`, `subgen_save_proxy`, `subgen_delete_proxy`, `subgen_test_proxy`
- **Rule Mirrors:** `subgen_list_mirrored_providers`, `subgen_check_rule_provider`, `subgen_refresh_rule_mirrors`
- **System:** `subgen_get_status`

</details>

### Security by Design

- **Built-in OAuth 2.1 + PKCE `S256` + RFC 7591 DCR** — full discovery (`/.well-known/oauth-*`), rotating refresh tokens with reuse detection, and instant session revocation via the Admin API or `subctl`. Optional static Bearer token for CI/CLI scripts.
- **Least-privilege scopes (`mcp:read` < `mcp:write` < `mcp:admin`)** — capped globally by `SUBGEN_MCP_MAX_SCOPE`; the interactive consent screen pre-selects only `mcp:read`.
- **Secrets never leave the server** — `SUBGEN_SECRET`, admin credentials, and 3x-ui panel API tokens are write-only and never returned by any REST, UI, or MCP tool.

### Connect in 10 Seconds

```sh
# Claude Code (interactive OAuth 2.1 — no token to copy)
claude mcp add --transport http subgen https://sub.example.com/mcp
```

<details>
<summary>Setup snippets for Codex CLI, Antigravity (<code>agy</code>), and Gemini Web Connector</summary>

**Codex CLI (`~/.codex/config.toml`):**
```toml
[mcp_servers.subgen]
url = "https://sub.example.com/mcp"
# Omit to authenticate via `codex mcp login subgen` (OAuth 2.1):
# bearer_token_env_var = "SUBGEN_MCP_TOKEN"
```

**Antigravity (`agy`):**
```json
{
  "mcpServers": {
    "subgen": {
      "url": "https://sub.example.com/mcp"
    }
  }
}
```

**Gemini Web Connector:** add a custom MCP connector with `https://sub.example.com/mcp` over public HTTPS (port `443`). Gemini discovers OAuth 2.1 metadata and authenticates via DCR automatically.

See [`docs/mcp.md`](docs/mcp.md) for static Bearer auth, reverse-proxy headers, and session management.

</details>

---

## Quick Start

> **No 3x-ui panel required to try it.** Boot the admin panel against an empty SQLite store and play with the visual routing builder right away — connect real 3x-ui panels whenever you're ready.

### Option A: Try locally in 15 seconds (Go 1.25+)

```sh
git clone https://github.com/Postlog/subgen.git && cd subgen
printf 'SUBGEN_SECRET=%s\nSUBGEN_ADMIN_PASSWORD=demo\nSUBGEN_LISTEN=127.0.0.1:2097\nSUBGEN_PUBLIC_BASE=http://127.0.0.1:2097\n' "$(openssl rand -hex 32)" > .env
go run ./cmd/migrate && go run ./cmd/service
```

Open **<http://127.0.0.1:2097/admin>** and sign in with `admin` / `demo`. Delete `db/` anytime to start fresh.

### Option B: Docker Compose (API + 5-min rule-mirror cron)

```sh
git clone https://github.com/Postlog/subgen.git && cd subgen
cp .env.example .env           # set SUBGEN_SECRET, SUBGEN_ADMIN_PASSWORD, and SUBGEN_LISTEN=0.0.0.0:2097
mkdir -p db && sudo chown -R 65532:65532 db
docker compose -f docker-compose.yml -f compose.cron.yml up -d --build
```

Compose runs one-shot migrations first, then starts the API and the 5-minute rule-mirror cron container.

### First 3 clicks in `/admin`

1. **Build your routing (`Mihomo config`)** — Create a `select` or `url-test` proxy-group, add a nested `AND` rule or an authored rule-provider, and watch live validation.
2. **Connect a 3x-ui panel (`Nodes`)** — Add a node using its Bearer API token (`x-ui setting -getApiToken`) and import its VLESS inbounds (or add Hysteria2 manually).
3. **Provision a subscriber (`Users`)** — Create a user, pick their inbounds across your fleet, and copy their tokenized Mihomo URL or one-tap **ClashMi** deeplink.

Edits take effect on the very next `/sub` request — no restarts, no config files to edit. Inspect rendered configs from the terminal anytime:

```sh
go run ./cmd/subctl -dump-fleet        # list every subId, token, and proxy
go run ./cmd/subctl -print <subId>     # render a subscriber's YAML to stdout
```

---

## UI Tour

A dark, mobile-responsive Vue 3 SPA modeled after 3x-ui v3 (Ant Design dark). Expand any static view below to inspect it in full resolution:

<details>
<summary><strong>Visual proxy-groups builder</strong> — <code>select</code> / <code>url-test</code> / <code>fallback</code>, member aliases, defaults, and hidden groups</summary>

![Visual proxy-groups builder](docs/img/hero_routing_builder.png)

</details>

<details>
<summary><strong>Routing rules &amp; rule-providers</strong> — nested <code>AND</code>/<code>OR</code>/<code>NOT</code> logic, UDP guard, authored &amp; mirrored lists</summary>

![Routing rules and rule-providers](docs/img/ui_rules_providers.png)

</details>

<details>
<summary><strong>Users &amp; live traffic</strong> — multi-node assignments, real-time panel traffic, and device freshness</summary>

![Users overview](docs/img/ui_users.png)

</details>

<details>
<summary><strong>Per-device tracking</strong> — named ClashMi devices (<code>X-HWID</code>) with delivered revision &amp; outdated alerts</summary>

![Subscription clients and named devices](docs/img/ui_user_devices.png)

</details>

<details>
<summary><strong>Multi-region 3x-ui fleet</strong> — VLESS REALITY / XHTTP, L4 SNI public ports, and Hysteria2</summary>

![Nodes fleet](docs/img/ui_nodes.png)

</details>

<details>
<summary><strong>Authored rule-provider editor</strong> — author and serve live classical rule lists straight from subgen</summary>

![Authored rule-provider editor](docs/img/ui_rule_provider.png)

</details>

<details>
<summary><strong>Dynamic outbound proxies</strong> — SOCKS5/HTTP egress routing for 3x-ui panels and rule mirrors</summary>

![Outbound proxies dialog](docs/img/ui_proxies.png)

</details>

---

## Configuration

Bootstrap settings live in `.env` (copy from [`.env.example`](.env.example)); all operational data lives in SQLite and is edited via `/admin` or `/mcp`.

| Variable | Required | Default | Purpose |
| --- | --- | --- | --- |
| `SUBGEN_SECRET` | **yes** | — | HMAC-SHA256 key for `/sub` tokens & admin sessions (`openssl rand -hex 32`). |
| `SUBGEN_ADMIN_PASSWORD` | **yes** | — | Admin panel password (gates `/admin` and `/admin/api/*`). |
| `SUBGEN_PUBLIC_BASE` | **yes** | — | External base URL (`http(s)://host[:port]`) embedded in subscription & live provider links. |
| `SUBGEN_ADMIN_USER` | no | `admin` | Admin login username. |
| `SUBGEN_LISTEN` | no | `0.0.0.0:2097` | Listen address (use `127.0.0.1:2097` for local bare-metal, `0.0.0.0:2097` inside Docker). |
| `SUBGEN_TLS_CERT` / `KEY` | no | — | Paths to TLS cert & key (leave both empty for plain HTTP / reverse proxy). |

<details>
<summary>Advanced, reverse-proxy &amp; MCP variables</summary>

| Variable | Default | Purpose |
| --- | --- | --- |
| `SUBGEN_DB_PATH` | `db/subgen.db` | SQLite database path (created if missing). |
| `SUBGEN_STATIC_DIR` | — | Serve admin UI live from disk for local frontend dev (leave empty in prod). |
| `SUBGEN_TRUSTED_PROXIES` | — | Comma-separated reverse-proxy CIDRs trusted for `X-Forwarded-For` rate limiting. |
| `SUBGEN_MCP_ENABLED` | `false` | Enable the Streamable HTTP `/mcp` server and OAuth 2.1 endpoints. |
| `SUBGEN_MCP_TOKEN` | — | Optional static Bearer token (`>= 32` chars) for CLI/automation MCP clients. |
| `SUBGEN_MCP_MAX_SCOPE` | `mcp:admin` | Global scope cap (`mcp:read` \| `mcp:write` \| `mcp:admin`). |

See [`.env.example`](.env.example) for the complete list including OAuth 2.1 DCR and pre-registered client options.

</details>

---

## FAQ

<details>
<summary><strong>Does subgen work with 3x-ui 2.x or other x-ui forks?</strong></summary>

No — `subgen` requires [`MHSanaei/3x-ui`](https://github.com/MHSanaei/3x-ui) `>= 3.1.0`, which introduced Bearer API tokens and native multi-inbound client identities (`/panel/api/clients/*`). You can still boot the admin UI and test the Mihomo routing builder with no 3x-ui panel connected.

</details>

<details>
<summary><strong>How is subgen different from subconverter or Sub-Store?</strong></summary>

`subconverter` and `Sub-Store` convert or aggregate existing subscription URLs. `subgen` sits directly on top of your 3x-ui panels: it provisions VLESS clients across your fleet, lets you design typed Mihomo proxy-groups and rules visually, mirrors blocked rulesets, serves live per-user `proxy-providers`, and tracks client device freshness.

</details>

<details>
<summary><strong>What happens when GitHub or an upstream ruleset host is blocked?</strong></summary>

Enable mirroring on any external rule-provider: `subgen` caches the file locally, refreshes it every 5 minutes via cron (optionally routed through a dynamic SOCKS5/HTTP outbound proxy), and keeps serving the last valid copy during upstream outages.

</details>

<details>
<summary><strong>Is it safe to enable the built-in MCP server on a public VPS?</strong></summary>

`/mcp` is disabled by default (`SUBGEN_MCP_ENABLED=false`). When enabled over HTTPS, it requires OAuth 2.1 (PKCE `S256`, CSRF consent defaulting to `mcp:read`, rotating refresh tokens) or a `>= 32`-char static Bearer token, caps permissions via `SUBGEN_MCP_MAX_SCOPE`, and never exposes `SUBGEN_SECRET` or 3x-ui panel tokens to any agent.

</details>

---

## Documentation

| Resource | What's inside |
| --- | --- |
| [`docs/subgen.md`](docs/subgen.md) | System architecture, routing & rendering design, 3x-ui compatibility matrix |
| [`docs/mcp.md`](docs/mcp.md) | Built-in MCP server (39 tools), OAuth 2.1 security model, and client setup |
| [`docs/deployment.md`](docs/deployment.md) | Docker Compose, Caddy/TLS reverse proxy, backups, secret rotation, CI deploy |
| [`docs/xui-and-ops.md`](docs/xui-and-ops.md) | 3x-ui v3 API quirks, client identity model, and local troubleshooting |
| [`SECURITY.md`](SECURITY.md) | Security model (HMAC tokens, OAuth 2.1 scopes, write-only secrets) and vulnerability reporting |
| [`CONTRIBUTING.md`](CONTRIBUTING.md) | Dev setup, `make` targets (`lint`, `test`, `integration`, `apitest`), MCP parity, codegen |
| [`AGENTS.md`](AGENTS.md) | Codebase map, layering invariants, and engineering conventions |
| [`openapi/`](openapi) & [`openspec/`](openspec) | OpenAPI contract (`ogen`) and behavioral specifications |
| [`CHANGELOG.md`](CHANGELOG.md) | Reverse-chronological history of every PR |

---

[MIT License](LICENSE) © postlog
