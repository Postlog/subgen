## MODIFIED Requirements

### Requirement: Preserve base YAML and append generated sections

Rendering SHALL keep the operator's base YAML preamble and append the generated `proxy-providers`,
`proxy-groups`, `rules`, `rule-providers`, and `sub-rules` sections without emitting an inline
`proxies:` array.

#### Scenario: Base preserved, generated appended

- **WHEN** a config with a base YAML preamble is rendered
- **THEN** the output contains the base YAML plus the generated sections, with no generated key duplicated in the base

## ADDED Requirements

### Requirement: Deliver proxies via server-filtered proxy-providers

Rendering SHALL deliver subscriber nodes through per-token HTTP `proxy-providers` with digest-scoped
`path:` values and the config's `proxiesInterval`:
- each proxy-group with inbound members SHALL reference its collision-free `group-<name>` provider via `use:` with no client-side `filter:` regex, propagating `health-check:` for health-check group types (`url-test`, `fallback`, `load-balance`) and setting `exclude-filter: ^__subgen_empty__$` when mixed with static `proxies:`,
- each direct `PolicyInbound` routing rule target available to the subscriber SHALL synthesize a `hidden: true` `select` wrapper group backed by `inbound-<id>`,
- configs with no groups and no direct inbound rule targets SHALL emit a general `proxies` provider pointing at `/sub/mihomo/{token}/proxies`.

#### Scenario: Group provider with health-check and direct fallback

- **WHEN** a `url-test` group references inbound members and a subscriber has assigned proxies
- **THEN** `proxy-providers` defines `group-<name>` with `health-check.enable: true` and `url` pointing to `/sub/mihomo/{token}/proxies/groups/{name}`, and the group uses `use: [group-<name>]`

#### Scenario: Direct inbound rule target uses hidden wrapper

- **WHEN** a top-level routing rule targets a `PolicyInbound` assigned to the subscriber
- **THEN** rendering emits a `hidden: true` `select` group `_inbound_<id>` backed by `inbound-<id>` at `/sub/mihomo/{token}/proxies/inbounds/{id}` and points the rule at that wrapper group

#### Scenario: Empty or revoked provider evicts cached credentials

- **WHEN** a proxy-provider payload has no remaining assigned proxies for the subscriber
- **THEN** the provider payload returns a single built-in `{name: "__subgen_empty__", type: "direct", udp: true}` entry so Mihomo overwrites stale cache files on disk without hiding built-in `DIRECT` in mixed groups
