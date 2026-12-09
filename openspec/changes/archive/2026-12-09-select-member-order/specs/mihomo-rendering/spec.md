## MODIFIED Requirements

### Requirement: Deliver proxies via server-filtered proxy-providers

Rendering SHALL deliver subscriber nodes through per-token HTTP `proxy-providers` with digest-scoped
`path:` values and the config's `proxiesInterval`:
- each proxy-group with inbound members that does not require ordered inbound wrapping SHALL reference its collision-free `group-<name>` provider via `use:` with no client-side `filter:` regex, propagating `health-check:` for health-check group types (`url-test`, `fallback`, `load-balance`), setting `exclude-filter: ^__subgen_empty__$` when mixed with static `proxies:`, emitting `hidden: true` when the group's `hidden` flag is enabled, and setting `default-selected` on `select` groups to the explicitly marked default member's effective name when available to the subscriber,
- each mixed ordered proxy-group (`select`, `fallback`, or `relay`) where an inbound member precedes a static member SHALL preserve exact operator-defined member order by emitting all resolved members into `proxies:` and wrapping each subscriber-available inbound in a `hidden: true` `select` wrapper group backed by its shared live `/proxies/inbounds/{id}` provider (named with the member's effective display name — member alias, else config inbound alias, else node inbound name — and deduplicated by display name for `select` groups, or named `_inbound_<id>` for `fallback`/`relay`), omitting inbounds unavailable to the subscriber, omitting redundant provider-level `health-check:`, setting `exclude-filter: ^__subgen_empty__$` plus `empty-fallback: REJECT` so revoked inbounds fail closed on Mihomo v1.19+, and emitting `default-selected` on `select` groups only when an explicit default member is configured and available,
- each direct `PolicyInbound` routing rule target available to the subscriber SHALL synthesize (or reuse) the anonymous `hidden: true` `select` wrapper group `_inbound_<id>` backed by the same shared `inbound-<id>` provider (with `exclude-filter: ^__subgen_empty__$` and `empty-fallback: REJECT`),
- configs with no groups and no direct inbound rule targets SHALL emit a general `proxies` provider pointing at `/sub/mihomo/{token}/proxies`.

#### Scenario: Mixed ordered select group preserves operator member order

- **WHEN** a `select` group places one or more inbound members before a static member (e.g. `[VLESS, Hysteria2, DIRECT]`)
- **THEN** rendering emits all resolved members into `proxies:` in exact operator order, wraps each subscriber-available inbound in a deduplicated `hidden: true` `select` wrapper carrying its effective display name and backed by `inbound-<id>`, and omits `default-selected` unless an explicit default member is configured
