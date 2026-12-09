<div align="center">

# subgen

### One link for your entire 3x-ui fleet — with real Mihomo routing, live updates, and zero hand-written YAML.

Turn one or many [3x-ui](https://github.com/MHSanaei/3x-ui) panels into a self-hosted [mihomo](https://github.com/MetaCubeX/mihomo) (Clash.Meta) subscription platform.

[**Quick Start (60s)**](#quick-start) · [Why subgen?](#why-subgen) · [UI Tour](#ui-tour) · [MCP & AI](#built-in-mcp-server) · [Docs](#documentation)

</div>

| | |
| --- | --- |
| **Visual Routing, Zero YAML Pain**<br>Drag-and-drop `proxy-groups` (`select`, `url-test`, `fallback`, `relay`, aliases, hidden groups), nested `AND`/`OR`/`NOT` rules, block copy/paste, and live validation. | **Whole 3x-ui Fleet in One Link**<br>Aggregate any number of 3x-ui (`>= 3.1.0`) panels (VLESS REALITY / XHTTP & Hysteria2), provision users in one click, and hand out HMAC URLs or one-tap `clashmi://` deeplinks. |
| **Auto-Updating Live Providers**<br>Add a node or edit a rule — subscribers update automatically via live `/proxies*` providers, mirrored `.mrs`/`.yaml` rulesets (5-min cron), and your own authored classical rule lists. | **Never Leaks, Never Breaks**<br>Proxy UUIDs never appear in URLs, unreachable inbounds auto-drop per user, stale mirrors survive GitHub outages, and per-device tracking (`X-HWID`) flags outdated clients. |
| **AI-Native Operations (MCP)**<br>Built-in `/mcp` server with **39 scoped tools** + OAuth 2.1 — manage nodes, users, proxies, and routing directly from Claude Code, Codex CLI, Antigravity, or Gemini. | **Single Binary, Try Without 3x-ui**<br>Pure-Go SQLite (no CGO), embedded mobile-responsive dark Vue 3 SPA, distroless Docker image. Boot it empty and explore the routing builder in 60 seconds. |

![subgen visual routing builder — proxy-groups, member aliases, and default selection](docs/img/hero_routing_builder.png)

---

## Why subgen?

3x-ui's built-in Clash subscription only outputs a **flat `proxies:` list** — no proxy-groups, no routing rules, no rule-providers, and no multi-panel aggregation. Hand-editing YAML per client or juggling subconverter templates does not scale.

| | Plain 3x-ui subscription | **subgen** |
| --- | --- | --- |
| **Routing UX** | Flat proxy list only | Visual `proxy-groups`, logical `AND`/`OR`/`NOT` rules, UDP guards & `rule-providers` |
| **Multi-node fleet** | Separate link per panel | One link spanning all your 3x-ui panels + L4 SNI `public_port` overrides |
| **Per-user access** | Manual templates per user | Typed `PolicyRef` drops unreachable inbounds automatically; optional per-user custom configs |
| **Blocked rulesets** | Clients fail when GitHub is unreachable | Built-in mirror + 5-min cron + stale-while-outage serving + dynamic outbound proxies |
| **Client setup & tracking** | Raw URLs exposing UUIDs | HMAC-SHA256 URLs + `clashmi://` deeplinks + named devices (`X-HWID`) & freshness digest |
| **Operations** | Click across every panel | One dark SPA + live panel traffic + **39-tool MCP server** |

---

## Quick Start

> **No 3x-ui panel required to try it.** Boot the admin panel against an empty SQLite store and play with the visual routing builder right away — connect real 3x-ui panels whenever you're ready.

### Option A: Local (Go 1.25+)

```sh
git clone https://github.com/Postlog/subgen.git && cd subgen
cp .env.example .env           # set SUBGEN_SECRET (openssl rand -hex 32) and SUBGEN_ADMIN_PASSWORD
go run ./cmd/migrate           # create db/subgen.db
go run ./cmd/service           # serve on http://127.0.0.1:2097/admin
```

### Option B: Docker Compose (with rule-mirror cron)

```sh
git clone https://github.com/Postlog/subgen.git && cd subgen
cp .env.example .env           # set SUBGEN_SECRET, SUBGEN_ADMIN_PASSWORD, and SUBGEN_LISTEN=0.0.0.0:2097
mkdir -p db && sudo chown -R 65532:65532 db
docker compose -f docker-compose.yml -f compose.cron.yml up -d --build
```

Compose runs one-shot migrations first, then starts the API and the 5-minute rule-mirror cron container.

### First 3 clicks in `/admin`

1. **Build your routing (`Mihomo config`)** — Create a `select` or `url-test` proxy-group, add a nested `AND` rule or an authored rule-provider, and see live validation before saving.
2. **Connect a 3x-ui panel (`Nodes`)** — Add a node using its Bearer API token (`x-ui setting -getApiToken`) and import its VLESS inbounds (or add Hysteria2 manually).
3. **Provision a subscriber (`Users`)** — Create a user, pick their inbounds across your fleet, and copy their tokenized Mihomo URL or one-tap **ClashMi** deeplink.

Edits take effect on the very next `/sub` request — no restarts, no config files to edit. Inspect rendered configs from the terminal anytime:

```sh
go run ./cmd/subctl -dump-fleet        # list every subId, token, and proxy
go run ./cmd/subctl -print <subId>     # render a subscriber's YAML to stdout
```

---

## UI Tour

A dark, mobile-responsive Vue 3 SPA modeled after 3x-ui v3 (Ant Design dark). Expand any view below to inspect it:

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

## How It Works

```text
3x-ui panels (Bearer API) ──┐
                            ├──▶  subgen (SQLite + renderer)  ──▶  GET /sub/mihomo/{token}
Admin UI / MCP (/admin)   ──┘                                      ├─ YAML + profile headers
                                                                   ├─ /proxies* (live proxy-providers)
                                                                   └─ /rules/*  (mirrored & authored rulesets)
```

- **Zero secret leaks:** Subscription links use `token = HMAC-SHA256(secret, subId)` — proxy UUIDs never appear in URLs, and panel tokens never leave the server.
- **Bootstrap vs. state:** Only bootstrap settings live in `.env`; nodes, users, proxy-groups, rules, outbound proxies, and custom configs live in SQLite (`db/subgen.db`) and start clean with no hidden defaults.

---

## Configuration

Set these in `.env` (copy from [`.env.example`](.env.example)):

| Variable | Required | Default | Purpose |
| --- | --- | --- | --- |
| `SUBGEN_SECRET` | **yes** | — | HMAC-SHA256 key for `/sub` tokens & admin sessions (`openssl rand -hex 32`). |
| `SUBGEN_ADMIN_PASSWORD` | **yes** | — | Admin panel password (empty disables `/admin`). |
| `SUBGEN_ADMIN_USER` | no | `admin` | Admin login username. |
| `SUBGEN_LISTEN` | no | `0.0.0.0:2097` | Listen address (use `127.0.0.1:2097` locally). |
| `SUBGEN_PUBLIC_BASE` | no | — | External base URL embedded in subscription links (e.g. `https://sub.example.com:2097`). |
| `SUBGEN_TLS_CERT` / `KEY` | no | — | Paths to TLS cert & key (leave both empty for plain HTTP). |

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

## Built-in MCP Server

Enable `SUBGEN_MCP_ENABLED=true` to operate your entire fleet from an AI agent over Streamable HTTP (`/mcp`) with **39 typed, scoped tools** and built-in OAuth 2.1 (PKCE `S256`, RFC 7591 DCR, session revocation):

```sh
# Claude Code (interactive OAuth 2.1)
claude mcp add --transport http subgen https://sub.example.com/mcp
```

Also works out of the box with **Codex CLI**, **Antigravity (`agy`)**, and **Gemini Web Connector**. See [`docs/subgen.md#built-in-mcp-server--oauth-21`](docs/subgen.md#built-in-mcp-server--oauth-21) for client snippets, scopes, and security guarantees.

---

## Documentation

| Resource | What's inside |
| --- | --- |
| [`docs/subgen.md`](docs/subgen.md) | Architecture deep-dive, operations, 3x-ui compatibility matrix, MCP setup |
| [`docs/xui-and-ops.md`](docs/xui-and-ops.md) | 3x-ui v3 API quirks, client identity model, Docker & local dev tips |
| [`CONTRIBUTING.md`](CONTRIBUTING.md) | Dev setup, `make` targets (`lint`, `test`, `integration`, `apitest`), codegen |
| [`AGENTS.md`](AGENTS.md) | Codebase map, layering invariants, and engineering conventions |
| [`openapi/`](openapi) & [`openspec/`](openspec) | OpenAPI contract (`ogen`) and behavioral specifications |
| [`CHANGELOG.md`](CHANGELOG.md) | Reverse-chronological history of every PR |

Production deploys run via the manual GitHub Actions workflow ([`.github/workflows/deploy.yml`](.github/workflows/deploy.yml)): `gh workflow run deploy.yml -f ref=main` (tests gate the deploy, distroless images build off-node, migrations run before restarting API + cron while `./db` persists).

---

[MIT License](LICENSE) © postlog · Go 1.25 · [CI Status](https://github.com/Postlog/subgen/actions/workflows/ci.yml)
