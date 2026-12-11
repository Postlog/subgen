# subgen — Architecture & System Design

`subgen` is a self-hosted subscription server for [mihomo](https://github.com/MetaCubeX/mihomo) (Clash.Meta) built on top of [`MHSanaei/3x-ui`](https://github.com/MHSanaei/3x-ui) (`>= 3.1.0`). It ships an embedded dark Vue 3 admin SPA and an optional built-in MCP server.

For related guides see:
- [`docs/deployment.md`](deployment.md) — Docker Compose, reverse proxy & TLS, backups, GitHub Actions deploy, `subctl`.
- [`docs/mcp.md`](mcp.md) — built-in MCP server (39 tools), OAuth 2.1 security model, and client setup.
- [`docs/xui-and-ops.md`](xui-and-ops.md) — 3x-ui v3 API quirks, client identity model, and local troubleshooting.

## Why a custom server

3x-ui's built-in Clash subscription emits only a flat `proxies:` list (hardcoded template, no proxy-groups, no rules, no rule-providers, single panel). External converters such as subconverter or Sub-Store add extra moving parts and template glue without managing user provisioning on panels. A single pure-Go binary with embedded SQLite gives full control over routing UX, live providers, tokenized subscriptions, device freshness tracking, and multi-panel provisioning with a tiny memory footprint (`GOMEMLIMIT=256MiB`).

## Configuration model

Configuration is split cleanly into two halves:

- **Bootstrap (`.env` / environment variables):** listener address, optional TLS cert/key, `SUBGEN_SECRET`, admin credentials, `SUBGEN_PUBLIC_BASE`, SQLite path, trusted reverse-proxy CIDRs, and MCP settings. Empty TLS paths serve plain HTTP (useful for local dev or behind Caddy/Nginx).
- **Operational state (SQLite `db/subgen.db`):** nodes and inbounds, outbound proxies, Mihomo proxy-groups, routing rules, external and authored rule-providers, base YAML, user records, per-user custom configs, subscription client fetch history, and device names. A fresh store starts empty — no defaults are seeded.

Inside SQLite, config ownership is anchored on **`subscription_configs`** (`user_id NULL` = the shared base; one optional custom row per user per engine `kind`). Mihomo content tables are prefixed **`mihomo_`** (`mihomo_proxy_groups`, `mihomo_proxy_group_members`, `mihomo_routing_rules`, `mihomo_rule_providers`, `mihomo_settings`, `mihomo_inbound_aliases`) and scoped by `config_id`.

## System design

```text
3x-ui panels (Bearer API) ──┐
                            ├──▶  subgen (SQLite + renderer)  ──▶  GET /sub/mihomo/{token}
Admin UI (/admin) & /mcp  ──┘                                      ├─ YAML + profile headers
                                                                   ├─ /proxies* (live proxy-providers)
                                                                   └─ /rules/*  (mirrored & authored rulesets)
```

- **Source-of-truth split:** 3x-ui holds the Xray runtime plumbing (inbounds, client UUIDs, live traffic). `subgen` owns fleet topology, routing definitions, subscriber assignments, and provisions clients onto panels via the Bearer API (`Authorization: Bearer <token>`, issued with `x-ui setting -getApiToken`).
- **Typed `PolicyRef` routing:** Proxy-group members and routing rule targets share one typed `PolicyRef` (`PolicyKind`: built-in policy, inbound by ID, or another group — no magic strings). At render time, inbounds a subscriber does not have are dropped cleanly from rules and groups (falling empty groups back to `DIRECT`), so every rendered config remains referentially intact.
- **Live proxy-providers:** Subscriber nodes are delivered via server-filtered HTTP `proxy-providers` (`/sub/mihomo/{token}/proxies`, `/proxies/groups/{name}`, `/proxies/inbounds/{id}`) with configurable refresh intervals, health-check propagation, live `DIRECT`/`REJECT` entries inside ordered group providers, save/edit validation against wrapper-requiring group orders, and `empty-fallback: REJECT` / cache-eviction handling on revocation.
- **Rule-providers (external mirrored & authored):**
  - **External providers** (`domain` / `ipcidr` / `classical`, format `mrs` / `yaml` / `text`) support optional mirroring through `/rules/<name><ext>?config=<id>`. Each provider has independent client refresh (`interval`) and mirror refresh (`mirror_interval`) TTLs. A built-in probe (`POST /admin/api/config/mihomo/provider/check`) validates reachability and format (`.mrs` zstd frame magic `28 B5 2F FD`, `yaml` `payload:`, UTF-8 `text`). Existing local mirrors are served at any age during upstream outages while a 5-minute cron refreshes due mirrors.
  - **Authored classical providers** are built directly in `subgen` (including bulk-import lines) and served live per subscriber at `/sub/mihomo/{token}/rules/{name}` without hitting external origins or panels.
- **Dynamic outbound proxies:** Operators can register `http://`, `https://`, `socks5://`, and `socks5h://` proxies in SQLite (with live reachability testing and masked credentials) and assign them to specific 3x-ui panels or mirrored external rule-providers. Multiple proxies on a target are selected uniformly at random per request.
- **Shared base + per-user custom configs:** Every subscriber receives the shared base config unless cloned into an independent per-user custom snapshot (`subscription_configs`). Future edits to the base do not overwrite custom snapshots.
- **Tokenized URLs & delivery freshness:** Subscription tokens use `token = HMAC-SHA256(SUBGEN_SECRET, subId)`, indexed by SHA-256 digest in SQLite — proxy UUIDs never appear in URLs. Every `/sub` fetch records the sanitized `User-Agent`, `X-HWID` (enabled in `clashmi://` deeplinks), config revision, and a canonical SHA-256 delivery digest of the rendered YAML + profile headers. Comparing each client's delivered digest against the user's current rendered config accurately surfaces outdated devices in the UI and MCP.
- **Resilient panel reads:** The Users directory loads immediately from SQLite while panel traffic is fetched in parallel. Complete panel observations are coalesced and shared across readers for 15 seconds (3 seconds when a panel is unreachable), and invalidated immediately after node or user mutations.

## Panel API compatibility

Both `cmd/service` and `cmd/subctl` talk to panels through `internal/service/xuipanel`, which detects the installed 3x-ui version and selects the right operation implementation. All paths below are relative to `/panel/api`:

| Operation | 3.1.x | 3.2.0 and later |
| --- | --- | --- |
| Discover installed panel version | `GET server/status` (`obj.panelVersion`) | Same |
| List full inbounds | `GET inbounds/list` | Same |
| List inbound options | `GET inbounds/options` | Same |
| Read client and inbound IDs | `GET clients/get/:email` | Same (3.2.7+ reports effective flow across attachments) |
| Create client on specified inbounds | `POST clients/add` | Same |
| Delete client | `POST clients/del/:email` | Same |
| Create a page of clients | `POST clients/add` per identity | `POST clients/bulkCreate` |
| Attach a page to one inbound | `POST clients/:email/attach` per identity | `POST clients/bulkAttach` with explicit emails |

`MHSanaei/3x-ui` `3.1.0` introduced separate client identities with multiple inbound attachments (`3.0.2` used inbound-local management and is unsupported). See the [3.1.0 client routes](https://github.com/MHSanaei/3x-ui/blob/v3.1.0/web/controller/client.go) and [3.2.0 bulk APIs](https://github.com/MHSanaei/3x-ui/blob/v3.2.0/web/controller/client.go).

Node registration verifies panel compatibility before saving (unsupported version returns HTTP `400`; unreachable/unauthenticated status returns HTTP `502`). Version discovery is cached per panel for 5 minutes; connection and auth errors retry on the next call.

## Admin panel

The admin panel at `/admin` is a mobile-responsive **Vue 3 SPA** (global build, no bundler, embedded via `//go:embed static`, styled after 3x-ui v3 Ant Design dark). Set `SUBGEN_STATIC_DIR=internal/handlers/web/static` during local development for instant reload without rebuilding Go.

- **Users:** Search and filter by inbound, view live panel traffic, inspect per-user subscription links (raw Mihomo URL + `clashmi://` deeplink) and per-device fetch history (`X-HWID` naming, delivered revision, and outdated status). Creating/editing a user provisions a single 3x-ui client per panel (`email = nickname`, one `uuid`, shared `subId`) attached to all selected inbounds. Collision checks refuse to overwrite foreign or orphaned panel clients that `subgen` does not own. **Recreate** re-binds drifted panel clients while keeping the same `subId` and subscription URL.
- **Nodes:** Register 3x-ui panels (`>= 3.1.0`) with VLESS inbounds (panel import or manual settings for REALITY with `X25519MLKEM768`, XHTTP, WS, gRPC, TCP, per-inbound UDP support, optional L4 SNI `public_port` override, and custom Mihomo proxy options) and manually configured Hysteria2 inbounds. Deleting a node or inbound is blocked while referenced by any user, group, or rule.
- **Mihomo config:** Schema-driven visual builder (`GET /admin/api/config/mihomo/schema` — zero Mihomo taxonomy hardcoded in the frontend):
  - Subscription settings (`Profile-Title`, filename, `Profile-Update-Interval`, live `proxy-providers` refresh interval, `Hide GLOBAL`, `Block unsupported UDP`, per-config inbound display names).
  - Drag-and-drop **proxy-groups** (`select`, `url-test`, `fallback`, `load-balance`, `relay`, `hidden` groups, member aliases, explicit `default-selected`) and recursive `AND`/`OR`/`NOT` **routing rules** with multi-select copy/paste/undo across drafts and inline warnings.
  - **Rule-providers** (external with optional mirroring + outbound proxy binding, or authored classical rule lists with bulk-add) and a **Monaco YAML editor** with live syntax validation for base settings.
  - Scope dropdown switching between **All** (shared base) and per-user custom configs.
- **Outbound Proxies:** Header modal (`Proxy`) for managing SOCKS5/HTTP egress proxies, testing connectivity, revealing masked passwords on demand, and binding proxies to panels and mirrored providers.

## Profile names & issuing subscriptions

For a subscriber `alex`, setting profile title `Atlas VPN` and filename `atlas.yaml` produces `Atlas VPN - alex` and `atlas-alex.yaml` in the response headers (`Profile-Title`, `Content-Disposition`).

To onboard a subscriber:
1. Open `/admin` → **Nodes** and add your 3x-ui panel (`x-ui setting -getApiToken`) and inbounds.
2. Open **Mihomo config**, wire the inbounds into your proxy-groups and rules, and save.
3. Open **Users** → **+ New user**, select inbounds, then click **Info** → **Links** to copy the raw subscription URL (`https://sub.example.com/sub/mihomo/<token>`) or one-tap **ClashMi** deeplink.
