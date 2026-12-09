<div align="center">

# subgen

**Turn a fleet of [3x-ui](https://github.com/MHSanaei/3x-ui) panels into a full-featured [mihomo](https://github.com/MetaCubeX/mihomo) (Clash.Meta) subscription platform.**

Visual routing builder · Live proxy-providers · Rule-provider mirroring · One-click user provisioning · Built-in MCP server

[![CI](https://github.com/Postlog/subgen/actions/workflows/ci.yml/badge.svg)](https://github.com/Postlog/subgen/actions/workflows/ci.yml)
![Go 1.25](https://img.shields.io/badge/Go-1.25-00ADD8?logo=go&logoColor=white)
![Engine: mihomo / Clash.Meta](https://img.shields.io/badge/engine-mihomo%20%2F%20Clash.Meta-1668dc)
![MCP: 39 Tools](https://img.shields.io/badge/MCP-39%20tools%20%2B%20OAuth%202.1-6e40c9)
![License: MIT](https://img.shields.io/badge/License-MIT-green.svg)

[Why subgen](#why-subgen) · [Features](#features) · [Quick Start](#quick-start) · [UI Tour](#ui-tour) · [MCP](#built-in-mcp-server) · [Docs](#documentation)

</div>

![subgen visual routing builder — proxy-groups, member aliases, and default selection](docs/img/hero_routing_builder.png)

---

## Why subgen?

3x-ui's built-in Clash subscription only outputs a **flat `proxies:` list** — no proxy-groups, no routing rules, no rule-providers, and no multi-panel aggregation. Writing YAML by hand or gluing together subconverter templates does not scale.

| | Plain 3x-ui subscription | **subgen** |
| --- | --- | --- |
| **Routing UX** | Flat proxy list only | Visual drag-and-drop `proxy-groups`, logical `AND`/`OR`/`NOT` rules & `rule-providers` |
| **Multi-node fleet** | Separate link per panel | One tokenized link spanning your entire 3x-ui fleet |
| **Per-user access** | Manual templates per user | Typed `PolicyRef` auto-drops unreachable inbounds; optional per-user custom configs |
| **Blocked rulesets** | Clients fail when GitHub is unreachable | Built-in mirror + 5-min cron refresh + stale-while-outage serving + authored rule lists |
| **Client setup** | Raw URLs exposing UUIDs | HMAC-SHA256 URLs (zero UUIDs in links) + one-tap `clashmi://` deeplinks |
| **Operations** | Click across every panel | One dark SPA + **39-tool MCP server** for AI-assisted management |

---

## Features

- **Visual Mihomo Routing Builder** — Build `proxy-groups` (`select`, `url-test`, `fallback`, `load-balance`, `relay`, hidden groups, member aliases, explicit `default-selected`) and recursive `AND`/`OR`/`NOT` rules with drag-and-drop, block copy/paste/undo across configs, live validation, and a Monaco YAML editor for base settings.
- **Referentially Safe Per-User Configs** — Rules and group members share one typed `PolicyRef` model (built-in policy, inbound by ID, or group). Inbounds a subscriber doesn't have are automatically dropped at render time, and any user can fork the shared base into an independent custom config.
- **Multi-Panel 3x-ui Fleet & Provisioning** — Connect any number of 3x-ui (`>= 3.1.0`) panels via Bearer API. Import VLESS inbounds from panels (REALITY with `X25519MLKEM768`, XHTTP, per-inbound UDP policy) or configure Hysteria2 manually, override L4 SNI `public_port`, provision users across multiple panels in one click, and view live panel traffic.
- **Live Proxy-Providers & Device Tracking** — Deliver subscriber nodes via server-filtered HTTP `proxy-providers` (`/sub/mihomo/{token}/proxies*`), generate one-tap `clashmi://` deeplinks, and track every subscriber device (`X-HWID` custom labels + SHA-256 delivery digest freshness).
- **Unbreakable Rule-Providers & Outbound Proxies** — Mirror upstream `.mrs`/`.yaml`/`.txt` rulesets through subgen with background cron refresh, author your own live classical rule lists directly in the UI, and route panel or mirror fetches through dynamic `http`/`https`/`socks5` outbound proxies.
- **Built-in MCP Server & OAuth 2.1** — Optional stateless Streamable HTTP `/mcp` endpoint with **39 typed, scoped tools** (`mcp:read` / `mcp:write` / `mcp:admin`) for Claude Code, Codex CLI, Antigravity, and Gemini Web Connector.
- **Single Static Binary, Tiny Footprint** — Pure-Go SQLite (`modernc.org/sqlite`, zero CGO), embedded mobile-responsive Vue 3 SPA (no frontend build step), and a distroless non-root Docker image.

---

## Quick Start

> **No 3x-ui panel required to try it.** Boot the admin panel against an empty SQLite store and explore the visual routing builder right away — connect real 3x-ui panels whenever you're ready.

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

### First 3 steps in `/admin`

1. **Explore the Routing Builder (`Mihomo config`)** — Create a `select` or `url-test` proxy-group, add a nested `AND` rule or an authored rule-provider, and see live validation before saving.
2. **Connect a 3x-ui Panel (`Nodes`)** — Add a node using its Bearer API token (`x-ui setting -getApiToken`) and import its VLESS inbounds (or add Hysteria2 manually).
3. **Provision a Subscriber (`Users`)** — Create a user, pick their inbounds across your fleet, and copy their tokenized Mihomo URL or one-tap **ClashMi** deeplink.

Edits take effect on the very next `/sub` request — no restarts, no config files to edit. To inspect rendered output from the terminal:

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
<summary>Advanced, reverse-proxy & MCP variables</summary>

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

## License

[MIT](LICENSE) © postlog
