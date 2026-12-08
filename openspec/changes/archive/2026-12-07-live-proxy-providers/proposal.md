# Proposal: Live Proxy-Providers

## Why

Mihomo clients refresh a top-level subscription only when the user manually reloads the profile or when the client app's `Profile-Update-Interval` fires (and many apps require disconnecting/reconnecting to re-read the profile). Delivering proxies inline under `proxies:` forces a full profile reload whenever an operator adds an inbound, rotates credentials, renames a subscription alias, reorders a group, or revokes access.

## What Changes

- Add `proxies_interval` (seconds, default `3600`, validated `>= 1`) to `mihomo_profile` (`migrations/0022-proxies-interval.sql`), `mihomo.Profile`, `MihomoConfig` OpenAPI schema, and the admin SPA (including block copy/paste and fallback/relay ordering warnings).
- Add `"proxy-providers"` to `mihomo.GeneratedKeys()`.
- Serve live proxy-provider YAML documents at three public per-token endpoints:
  - `GET /sub/{kind}/{token}/proxies` — all assigned proxies (used by minimal configs with no groups or direct inbound rules),
  - `GET /sub/{kind}/{token}/proxies/groups/{name}` — inbound members of a specific group in exact operator order,
  - `GET /sub/{kind}/{token}/proxies/inbounds/{id}` — a single inbound referenced directly by a routing rule.
- Render subscriptions with server-filtered `proxy-providers` instead of inline `proxies:`:
  - per-group `use: [group-<name>]` with no client-side `filter:` regex and with `health-check:` propagated for health-check group types (`url-test`, `fallback`, `load-balance`),
  - automatic hidden `select` wrapper groups (`hidden: true`, `_inbound_<id>`) backed by `inbound-<id>` for direct `PolicyInbound` rule targets (preserving `#141` UDP guard generation),
  - SHA-256 digest-scoped local `path:` (`./providers/<sha256[:16]>.yaml`),
  - direct fallback `{name: "__subgen_empty__", type: "direct", udp: true}` when a provider has no assigned proxies so Mihomo accepts the update and evicts revoked credentials from disk cache, with `exclude-filter: ^__subgen_empty__$` on mixed `proxies:` + `use:` groups (preserving built-in `DIRECT`).

## Capabilities

- `mihomo-config`: `proxiesInterval` profile knob, `"proxy-providers"` generated key guard, SPA warnings for mixed `fallback`/`relay` member ordering.
- `mihomo-rendering`: Server-filtered `proxy-providers`, per-group `use:` + `health-check:` propagation, hidden `_inbound_<id>` wrapper groups for direct inbound rules, direct empty-state fallback.
- `subscription-delivery`: Public live proxy-provider endpoints `/sub/{kind}/{token}/proxies`, `/sub/{kind}/{token}/proxies/groups/{name}`, and `/sub/{kind}/{token}/proxies/inbounds/{id}`.
