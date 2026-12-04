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
  (see AGENTS.md “Client identity model”). Editing re-binds that client,
  preserving its uuid; subgen tracks per-inbound health.
- **Tokens:** `token = HMAC-SHA256(secret, subId)`, so proxy UUIDs never appear in
  the URL. SQLite indexes a digest of the token. Startup updates existing digests for the configured secret. Rotating `SUBGEN_SECRET` invalidates all old links.
- **Auto-propagation:** `Profile-Update-Interval` header drives client refresh. A
  rule-provider has **two independent TTLs**: `interval` (the mihomo client's ruleset
  auto-update, always rendered into the YAML) and `mirror_interval` (subgen's mirror
  cache TTL, checked by the five-minute cron job, default 24 hours) — both edited in the per-provider **edit
  modal** on the Mihomo config page. A **"check"** button there probes the URL
  (`POST /admin/api/config/mihomo/provider/check`, saves nothing): reachable? file
  present? content matches the declared format? — `.mrs` is detected by the **zstd**
  frame magic `28 B5 2F FD` (an `.mrs` is a zstd container, so no zstd dependency is
  pulled in), `yaml` by a parsed `payload:` list, `text` by non-HTML UTF-8 rule lines.
- **Resilience:** the Users directory reads current assignments from SQLite. Navigation reuses a full panel observation for 15 seconds and a partial one for three seconds. User, grant and node writes invalidate the observation. The explicit live endpoint still polls on request.
