# subgen — mihomo subscription server

`subgen` serves per-client mihomo (Clash.Meta) subscription configs and ships a
web admin panel. It exists because 3x-ui's built-in Clash subscription only emits
a flat `proxies` list — no proxy-groups, rules, or rule-providers — so it can't
express the routing UX we want. Engineering detail and layout are in
[`../README.md`](../README.md); this page is the design rationale and
operations.

## Why a custom server

We evaluated reusing 3x-ui's clash sub (insufficient: proxies-only, hardcoded
template, first inbound only) and converters like subconverter/Sub-Store (extra
service + template wrestling). A small Go server gives full control of the
selector UX, rule-providers, per-client tokens and auto-propagation, with a tiny
footprint suitable for the 1 GB RU1 node.

## Configuration model

Two clean halves:

- **Bootstrap** → environment / a local `.env` in the repo (`.env`,
  gitignored, next to `.env.example`): listener, TLS cert/key, `SUBGEN_SECRET`,
  admin creds, `SUBGEN_PUBLIC_BASE`, db path. Empty TLS cert/key → plain HTTP
  (local dev).
- **Operational data** → the **SQLite store** (`db/subgen.db`): the node
  registry, the mihomo **proxy-groups + routing rules**, rule-providers, the base
  YAML, the **user records**, and **per-user custom configs**. All edited through
  `/admin`. A fresh store is **empty** — no defaults are seeded; the operator fills in
  everything through the panel. There is no `routing.yaml`. Inside the one file, tables
  are split logically: the config-ownership anchor is **`subscription_configs`**
  (`user_id NULL` = the shared base; one custom row per user per engine `kind`);
  mihomo-config tables are prefixed **`mihomo_`** (`mihomo_proxy_groups`,
  `mihomo_proxy_group_members`, `mihomo_routing_rules`, `mihomo_rule_providers`,
  `mihomo_settings`) and are **scoped by `config_id`** (FK → `subscription_configs`);
  subgen-admin tables (`nodes`, `node_inbounds`, `users`, `user_connections`) are
  unprefixed. (SQLite has no in-file schemas, and FKs can't cross attached databases —
  one file keeps the inbound↔rule/member FKs working.)

## Design

```
node registry (SQLite)  +  3x-ui /panel/api/inbounds/list  ─►  BuildFleet  ─►  render mihomo YAML
                                                                              │
client GET /sub/{kind}/{token} ──(token = HMAC(secret, subId))──►  resolve subId ───┴─►  YAML + headers
```

- **Source-of-truth split:** 3x-ui holds the raw Xray plumbing (inbounds, client
  UUIDs, REALITY keys), read via the Bearer API. subgen's store owns *who/how
  routes* (nodes, proxy-groups, routing rules, users) and provisions clients into
  3x-ui from it.
- **Auth:** Bearer API token per panel. `Authorization: Bearer
  <token>` — no login/cookie/CSRF. Issue with `x-ui setting -getApiToken`.
- **Routing is operator-defined, typed, per-subscriber:** the operator builds
  mihomo **proxy-groups** (e.g. a `select` switcher `🎯 Proxy`) and **routing
  rules** in the panel. A rule's target and a group's members are the **same typed
  `PolicyRef`** — a built-in policy, an **inbound** (by id), or another group (no
  magic strings; resolved by typed `PolicyKind`). `render` resolves each ref
  for the subscriber, **dropping** an `inbound` ref the subscriber lacks (from
  rules and group members) and falling an empty group back to `DIRECT`. So the
  generated config is always referentially intact and auto-scales as nodes/inbounds
  are added. A proxy's wire-name is the inbound's **name**
  (e.g. `smart`), unique across the fleet.
- **Base + per-user custom configs:** there is one shared **base** config and, per
  user, an optional **custom config** — a full **snapshot** of the base, cloned at
  create time and then edited independently (later base edits do **not** propagate).
  Ownership is an engine-agnostic anchor (`subscription_configs`: `user_id NULL` = base,
  one custom per user per `kind`); the `mihomo_*` content is scoped by `config_id`, and
  the save path replaces only the rows of the targeted config. On `/sub/{kind}/{token}`
  subgen resolves token → user → their custom config for that engine, else the base.
  The engine is a URL segment dispatched by a per-`kind` **renderer registry** (mihomo
  today); adding xray/sing-box is a new renderer + `<engine>_*` content tables on the
  same anchor — identity/ownership/admin-API don't change.
- **Users are service-owned:** created in the panel (a unique nickname + any number
  of inbounds); subgen mints a `sub_id` and stores one
  `user_connections` row per chosen inbound. On each panel the user is **one
  3x-ui client** (email = nickname, one uuid, the shared sub_id) bound to all its
  inbounds there via a single `addClient(inboundIds=[…])` — 3x-ui's native
  multi-inbound client, so delete-by-email and inbound edits stay unambiguous
  (see [Client identity model](xui-and-ops.md#client-identity-model)). Editing re-binds that client,
  preserving its uuid; subgen tracks per-inbound health.
- **Tokens:** `token = HMAC-SHA256(secret, subId)`, so proxy UUIDs never appear in
  the URL. SQLite indexes the SHA-256 digest of the URL token. Subgen writes it when creating a user. After upgrading through migration 0010, populate `users.subscription_digest` manually for existing users. Their URLs return 404 until populated, then work with the same secret. Rotating `SUBGEN_SECRET` invalidates old URLs and requires a manual digest update for existing users before their new URLs work.
- **Auto-propagation:** `Profile-Update-Interval` header drives client refresh. A
  rule-provider has **two independent TTLs**: `interval` (the mihomo client's ruleset
  auto-update, always rendered into the YAML) and `mirror_interval` (subgen's mirror
  cache TTL, checked by the five-minute cron job, default 24 hours) — both edited in the per-provider **edit
  modal** on the Mihomo config page. A **"check"** button there probes the URL
  (`POST /admin/api/config/mihomo/provider/check`, saves nothing): reachable? file
  present? content matches the declared format? — `.mrs` is detected by the **zstd**
  frame magic `28 B5 2F FD` (an `.mrs` is a zstd container, so no zstd dependency is
  pulled in), `yaml` by a parsed `payload:` list, `text` by non-HTML UTF-8 rule lines.
- **Resilience:** the Users directory reads current assignments from SQLite. All Users API clients reuse a complete panel observation for 15 seconds and a partial one for three seconds. The first request after expiry starts a single poll shared by concurrent readers. An idle service sends no observation polls. Direct edits in 3x-ui, traffic increments or resets, and changes in reachability become visible on that poll. Subgen explicitly drops the observation after node changes and client writes that can change panel state, including ambiguous errors.

  rule-provider files are mirrored from GitHub and served from
  `/rules/<name><ext>?config=<id>` (RU networks often can't reach GitHub). The xui client uses
  the default system resolver — RU1's flaky host DNS was fixed at the host level, so
  the old custom-resolver workaround is gone.

## Panel API compatibility

Both the server and `subctl` use `internal/service/xuipanel`. The user use case owns subscriber identity, inbound selection, and local persistence. The panel service selects the implementation for each external operation. All paths below are relative to `/panel/api`.

| Operation | 3.1.x | 3.2.0 and later |
| --- | --- | --- |
| Discover installed panel version | GET `server/status`, field `obj.panelVersion` | Same |
| List full inbounds | GET `inbounds/list` | Same |
| List inbound options | GET `inbounds/options` | Same |
| Read client and inbound IDs | GET `clients/get/:email` | Same fields; since 3.2.7 the panel reports the effective flow across attachments |
| Create client on specified inbounds | POST `clients/add` | Same |
| Delete client | POST `clients/del/:email` | Same |
| Create a page of clients | POST `clients/add` per identity | POST `clients/bulkCreate` |
| Attach a page to one inbound | POST `clients/:email/attach` per identity | POST `clients/bulkAttach` with explicit emails |

3.1.0 introduced separate client identities with multiple inbound attachments. 3.0.2 used inbound-local management. See the [3.0.2 API router](https://github.com/MHSanaei/3x-ui/blob/v3.0.2/web/controller/api.go), [3.1.0 client routes](https://github.com/MHSanaei/3x-ui/blob/v3.1.0/web/controller/client.go) and [3.2.0 bulk APIs](https://github.com/MHSanaei/3x-ui/blob/v3.2.0/web/controller/client.go).

The 3.12 async selection form is a separate API contract; explicit email requests return a synchronous result. [3.2.7 flow lookup](https://github.com/MHSanaei/3x-ui/blob/v3.2.7/web/controller/client.go#L86-L105) · [3.12.0 attach handler](https://github.com/MHSanaei/3x-ui/blob/v3.12.0/internal/web/controller/client.go#L451-L475).

Node registration refreshes the installed version before saving any node, including manually configured and static-only nodes. A compatibility failure returns HTTP 400; a failed authenticated status request returns HTTP 502. Discovery for normal operations is shared per target for five minutes. Connection and authentication errors are retried on the next operation. The registry accepts stable releases starting at 3.1.0. Newer releases automatically use the latest applicable implementation for each operation. When adding an API variant, run the API suites against the candidate image and review the response and side effects. Alternative implementations must preserve client identity, access and confirmed results.

## Operations

- **Where:** runs on RU1 as two long-lived Docker services from `~/subgen`
  (`docker-compose.yml`, `compose.cron.yml` and `.env` shipped by the Deploy workflow, store bind-mounted
  from `db/`, TLS via the acme cert mounted read-only, public port `2097/tcp`). The
  legacy systemd unit is stopped/disabled (its `systemd/` dir was removed from the repo).
- **Edit routing/nodes/users:** all in the `/admin` panel (see below). A single
  Save on the Mihomo config page persists proxy-groups + rules + providers + base
  YAML in one transaction, for the **selected scope** (the shared base, or a user's
  custom config); it takes effect on the next `/sub` request (the store is read live).
  The fleet is rebuilt per request. The admin reuses the node list for 30 seconds
  across tabs and refreshes it immediately after a node edit.
- **Edit bootstrap/secrets:** they live in the GitHub `prod` Environment
  (Secrets `SUBGEN_SECRET` + the admin login/password, Variables for host/domain/TLS
  paths) — change them there and re-run **Deploy**. Mirror edits take effect on the next file request.
- **Rule mirrors:** The API serves existing local files at any age, including during updates.
  A missing file triggers a first download. The `cron` service starts a separate
  one-shot process every five minutes. It reads the active catalog, fetches due sources
  sequentially and reports failures in its container logs. Shared sources use the shortest
  configured TTL for the same URL and format. The job and API share `rulesets/` next to
  SQLite on a local filesystem supporting advisory locks and atomic rename. Restarting
  either container preserves the files. Disabling a mapping prevents further access through it.
  Files from retired sources remain on disk.
- **Deploy:** the **Deploy** GitHub Actions workflow (`.github/workflows/deploy.yml`,
  manual `workflow_dispatch`): `lint + unit + integration` gate, then build the
  `linux/amd64` images on the runner, stream it over SSH (`docker save | ssh | docker
  load`), render `.env` from Secrets/Variables, ship `docker-compose.prod.yml` and `compose.cron.yml`,
  stop the old consumers, run the one-shot `migrate` service and start the API and cron after success, `/healthz` check. Build is off-node (RU1 can't compile); the
  `db/` bind-mount persists across deploys. The one-time GitHub/server setup (Secrets,
  Variables, deploy key, cert perms) is in `README.md`.
- **Debug:** `go run ./cmd/subctl -dump-fleet` (lists every subId, its token and proxies);
  `-print <subId>` (renders one config to stdout). Both read `./.env`.
- **Run locally:** `cp .env.example .env`, set `SUBGEN_SECRET`,
  leave TLS empty, run `go run ./cmd/migrate`, then `go run ./cmd/service` → http://127.0.0.1:2097/admin.
- **API tests:** `make -C apitest test` spins up two clean 3x-ui panels in
  docker, runs the create/edit/delete/recreate scenarios against them, and tears
  down — turnkey, no risk to prod. See `apitest/README.md` (the scenario
  catalog). They're behind the `apitest` build tag, so `go test ./...` skips them.

## Admin panel

A minimal **Vue 3 SPA** at **`/admin`** (Bootstrap CSS for styling + Vue global
build, no build step; enabled when `SUBGEN_ADMIN_USER`/`SUBGEN_ADMIN_PASSWORD` are
set). The backend serves a static shell (`index.html`) + pure JSON read endpoints
under `/admin/api/*`; the SPA fetches them and posts mutations back as JSON. Login
over the same TLS; session is a 12h HMAC-signed cookie. Three sections:

- **Users** — list (nickname, `subId`, connections, traffic, subscription
  link, health). **New user** is a collapsed panel (click to expand): a
  unique nickname (`^[a-z0-9_-]{1,32}$`, also the 3x-ui client email) + any number
  of inbounds (checkboxes, ≥1). **Edit** opens a modal to re-assign connections —
  `EditUser` reconciles per panel and re-binds that panel's single client to the
  new inbound set (preserving its uuid). **Delete** removes the user's client from
  every panel (by email = nickname) then the store row. Drifted clients get a
  **Recreate** button (full per-panel re-bind). **Collision guard:** if a target
  panel already has a client with this nickname (`email`) — an orphan, or a foreign/
  manual client — on a panel the user doesn't yet own, create/edit **abort and change
  nothing** (no store row, no panel write) with an error naming the panel; subgen
  **never deletes a client it doesn't own**, so resolve it on that panel. We only
  delete-and-re-add on panels the user already owns (re-bind / Recreate).
  `subId`/`uuid` are random per user and never collide in practice.
- **Nodes** — the node registry (CRUD): name, 3x-ui base URL + path, Bearer token
  (write-only), and an **inbound editor** — add **any number** of
  inbounds, each a `name` + `port` row (`name` allows letters (A-Z, a-z), digits, hyphens, spaces and country flags, e.g.
  `force`/`smart`, unique across the fleet. Ports are unique within each
  node). **New node** / **Edit**
  open in a **modal popup**. Existing inbounds round-trip by `node_inbounds.id`
  (the form sends it back), so editing a port keeps the id stable and the bound
  users intact. Leave either Hysteria2 password blank to keep its stored value on edit.
  The **Panel** column is a link to the panel UI. Fields are
  validated server-side (`validateNode`): host for clients = bare host **or IP**
  (no scheme/port), base URL = `https://host:port` only (host may be IP; no path),
  ports 1–65535, ≥1 inbound required. Deleting a node — or removing an inbound from
  it — is **blocked while that inbound is still referenced**: by a user connection
  **or** by a mihomo rule / proxy-group member (FK RESTRICT + a pre-check returns a
  clear error naming the node/inbound and the reason); detach those first. A new
  node's inbounds become available as **inbound PolicyRef options** in the Mihomo
  config constructors (wire them into a group/rule to route to them).
- **Mihomo config** — two visual **constructors** plus rule-providers and base YAML:
  - **Proxy-groups** — operator-defined mihomo proxy-groups (the former hardcoded
    group and the connection selector are now ordinary rows). Each group has
    a name, a type (`select`/`url-test`/`fallback`/`load-balance`/`relay`, with
    health-check url/interval/tolerance shown by type) and an **ordered list of
    members**, each a typed **PolicyRef** (a built-in policy / an inbound /
    another group). Drag-to-reorder (SortableJS).
  - **Rules** — ordered rule rows: a **type** select (mihomo matcher, grouped),
    a **value** (a rule-provider select for `RULE-SET`, hidden for `MATCH`, else a
    text input), a **no-resolve** toggle (IP matchers / `RULE-SET`), and a **target**
    PolicyRef picker. Drag-to-reorder; inline hints flag a missing trailing `MATCH`,
    a non-last `MATCH` whose target cannot return `PASS`, a `RULE-SET` pointing at an
    unknown provider, or a dangling group reference.
  - **mrs rule-providers** (add/del rows) and the **base YAML** textarea (everything
    except the generated sections; save rejects `proxies`/`proxy-groups`/`rules`/
    `rule-providers`).
  No magic strings: a rule/member target is a **typed `PolicyRef`**
  (`PolicyKind` + an optional inbound id / group id) resolved per-subscriber at
  render (`inbound`→the client's proxy for that inbound,
  dropped if the client lacks it; group/built-ins always resolve). Group references
  travel as **array indices** (the API never exposes raw group ids). One **Save**
  applies groups + rules + providers + base in a single transaction; it takes effect
  on the next `/sub` request (the store is read live).
  **Schema-driven UI:** the frontend hardcodes nothing — it fetches
  **`GET /admin/api/config/mihomo/schema`** (built from the `mihomo` catalogs) and
  renders every select/toggle/picker from it. The schema is per-section:
  `actions` (built-in policies, with labels), `ruleProvider` (`behaviors`/`formats`),
  `proxyGroup.types[]` (each: type, `usesHealthCheck`/`usesTolerance`, and **`items`**
  — the reference categories its members may point at), `rules.types[]` (each: type,
  `takesProvider`/`supportsNoResolve`/`isMatch`, and **`destinations`** — the
  categories its target may point at), and `generatedKeys`. A **reference category**
  is `actions` / `inbounds` / `groups`; the `policy-picker` renders only the
  categories the schema declares for the current type (the `inbounds` category =
  all fleet inbounds, with labels), so the taxonomy isn't baked into the UI. The
  mihomo-config endpoints live under **`/admin/api/config/mihomo`** (read), `…/schema`,
  `…/save`.
  - **Scope selector (base vs per-user custom):** a **Users** dropdown at the
    top of the page picks the edited config — **All** (the shared base) or a specific
    user's custom config; **Add custom config…** opens a user picker and
    **clones the base** into a new custom config bound to that user (a snapshot —
    independent thereafter). A banner on a custom scope offers **Delete** (drop it; the
    user falls back to the base). Read/save carry the scope (`?user=<id>` /
    `userId` in the save body); management is `…/customs` (list users with a custom
    config), `…/custom/create`, `…/custom/delete`. The engine is the URL segment
    (`/config/mihomo/…`), so other engines would mount parallel `/config/<engine>/…`
    routes over the same `subscription_configs` anchor.

The user form (a modal) lists **one checkbox per inbound** across all nodes (≥1),
labelled by the **inbound name**. Options render names but submit **inbound
ids** (`node_inbounds.id`, from `/api/nodes`' per-node `inbounds[]`) — the backend
resolves by id, never by the mutable node name. All mutating actions go
through **`fetch` + JSON**: success shows a toast (bottom-centre, with a fade/slide
transition) and the SPA re-fetches the affected list; while a mutation is in flight
every row action is disabled (the acting row shows a spinner); an error toasts and
leaves the form untouched, so nothing is lost. The SPA (`index.html`, `app.js`, `app.css`) + vendored
Vue/Bootstrap/SortableJS/js-yaml are served from the binary's **embedded** copy by
default (no CDN — RU1 DNS/censorship), or **live from disk** when `SUBGEN_STATIC_DIR`
points at the assets dir (edit + browser-reload, no Go rebuild — for local dev); the
YAML editor (Monaco) loads from a CDN. Rotate the admin password by editing
`SUBGEN_ADMIN_PASSWORD` in `.env` + `restart`.

## Profile names

For subscriber `postlog`, the title prefix `Freedom for` and filename prefix
`freedom_for` produce `Freedom for postlog` and `freedom_for_postlog.yaml`. The
filename prefix is literal, including any extension. Clash Mi derives the local
storage filename shown below the profile title from the subscription URL hash.

## Issuing a subscription to a client

1. `/admin` → **Users** → create (name + one or more inbounds) → **Copy**
   the link, or read it from the row.
2. Hand them `https://ru1.freedom.postlog.ru:2097/sub/mihomo/<token>`.
3. They add it as a subscription in ClashMi (see [clash-clients.md](https://github.com/Postlog/vpn-toolchain/blob/main/docs/clash-clients.md)).

**Recreate** keeps the same `subId` (it only re-binds the panel clients), so
the subscription link stays valid. Only deleting and creating a new user mints a
new `subId` → a new link.

## Adding a node to the subscription

1. `/admin` → **Nodes** → add the panel (base URL + secret path + Bearer token) and
   one or more inbounds (`name` + `port`).
2. `/admin` → **Mihomo config** → reference the new inbound where you want it: as an
   **inbound** member of your `🎯 Proxy` switcher group, and/or as a rule target.
   (Unlike the old auto-built selector, group membership is now explicit data.)
3. Save — it takes effect on the next `/sub` request; no file edits, no restart. The
   proxy's wire-name is the inbound's name, unique across the fleet.

## Built-in MCP server & OAuth 2.1

When `SUBGEN_MCP_ENABLED=true`, subgen exposes a stateless **Streamable HTTP** MCP server
at `/mcp` with **39 typed `subgen_*` tools** covering service status, nodes/inbounds (including
3x-ui live probing and VLESS import), outbound proxies (list/save/delete/test and node/provider
bindings), users/provisioning, subscription history/freshness
(delivered-digest status) and device names, non-recording subscription YAML, live proxy-provider,
and authored rule-provider rendering, fleet snapshots, Mihomo config editing/validation (external
and authored classical rule-providers), and rule-mirror operations.

### Security & scopes

- **Server secrets never leave the server:** `SUBGEN_SECRET`, `SUBGEN_ADMIN_PASSWORD`,
  `SUBGEN_MCP_TOKEN`, `SUBGEN_MCP_OAUTH_SECRET`, `SUBGEN_MCP_OAUTH_CLIENT_SECRET`, and
  3x-ui panel API tokens (`nodes.token`) are write-only and never returned by any REST,
  UI, or MCP endpoint. Outbound proxy passwords are omitted from `GET /admin/api/proxies`
  and default `subgen_list_proxies` responses — they are revealed only on explicit admin
  action (`POST /admin/api/proxies/password` via the UI eye toggle, or
  `subgen_list_proxies(show_password=true)` under `mcp:admin`). Client-facing YAML
  parameters (such as Hysteria2 passwords) are treated as regular editable parameters.
- **Hierarchical scopes:** `mcp:read` < `mcp:write` < `mcp:admin`, capped globally by
  `SUBGEN_MCP_MAX_SCOPE`. The `/oauth/authorize` consent screen pre-checks only `mcp:read`
  by default.
- **OAuth 2.1 Authorization Server:** serves RFC 9728 protected-resource metadata
  (`/.well-known/oauth-protected-resource/mcp`), RFC 8414 metadata
  (`/.well-known/oauth-authorization-server`), optional RFC 7591 Dynamic Client
  Registration (`/oauth/register`), Double-Submit CSRF consent (`/oauth/authorize`),
  PKCE `S256` + RFC 8707 `resource` + rotating refresh tokens with reuse detection
  (`/oauth/token`), and RFC 7009 revocation (`/oauth/revoke`). Rotating
  `SUBGEN_ADMIN_PASSWORD` immediately invalidates all issued OAuth access and refresh
  tokens.
- **Session management:** operators can inspect and revoke active MCP OAuth sessions via
  `GET /admin/api/mcp/sessions`, `POST /admin/api/mcp/sessions/revoke`, or the CLI:
  ```sh
  go run ./cmd/subctl -mcp-sessions
  go run ./cmd/subctl -revoke-mcp-session <family_id|all>
  ```

### Connecting MCP clients

For **Gemini Web Connector**, expose subgen over public HTTPS on port `443` with a
trusted CA certificate (e.g. a reverse proxy forwarding `https://sub.example.com` to
`http://127.0.0.1:2097` and setting `SUBGEN_TRUSTED_PROXIES=127.0.0.1/32`).

- **Claude Code (OAuth 2.1):**
  ```sh
  claude mcp add --transport http subgen https://sub.example.com/mcp
  ```
- **Claude Code (static Bearer token):**
  ```sh
  claude mcp add --transport http subgen https://sub.example.com/mcp \
    --header "Authorization: Bearer $SUBGEN_MCP_TOKEN"
  ```
- **Codex CLI (`~/.codex/config.toml`):**
  ```toml
  [mcp_servers.subgen]
  url = "https://sub.example.com/mcp"
  # Optional static token (omit to use `codex mcp login subgen` with OAuth 2.1):
  bearer_token_env_var = "SUBGEN_MCP_TOKEN"
  ```
- **Antigravity (`agy`):**
  ```json
  {
    "mcpServers": {
      "subgen": {
        "url": "https://sub.example.com/mcp"
      }
    }
  }
  ```
  (Omit `headers` to authenticate via OAuth 2.1 DCR, or add `"headers": {"Authorization": "Bearer YOUR_SUBGEN_MCP_TOKEN"}` for static Bearer auth.)
  Omit `headers` to authenticate interactively via OAuth 2.1 discovery + DCR + PKCE.
- **Gemini Web Connector:** add a custom MCP connector with URL
  `https://sub.example.com/mcp`. Gemini discovers RFC 9728 / RFC 8414 endpoints and
  authenticates via DCR (or pre-registered `SUBGEN_MCP_OAUTH_CLIENT_ID` /
  `SUBGEN_MCP_OAUTH_CLIENT_SECRET` / `SUBGEN_MCP_OAUTH_REDIRECT_URIS`).
