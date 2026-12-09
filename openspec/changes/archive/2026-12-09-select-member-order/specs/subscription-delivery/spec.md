## MODIFIED Requirements

### Requirement: Live proxy-provider endpoints

Subgen SHALL serve live per-subscriber proxy-provider YAML documents with `X-Content-Type-Options: nosniff` at:
- `GET /sub/{kind}/{token}/proxies` (all assigned proxies with config-scoped aliases),
- `GET /sub/{kind}/{token}/proxies/groups/{name}` (inbound members of the named group in exact saved order),
- `GET /sub/{kind}/{token}/proxies/inbounds/{id}` (single inbound referenced by a direct routing rule or wrapped ordered `select`/`fallback`/`relay` group, emitted under the reserved internal proxy name `__subgen_inbound_<id>__` so it never collides with a hidden wrapper group's display name).

#### Scenario: Live group and inbound updates without reloading profile

- **WHEN** an operator reorders group members, updates an inbound alias, or revokes a user's inbound assignment
- **THEN** subsequent fetches of the previously advertised `/proxies/groups/{name}` and `/proxies/inbounds/{id}` URLs immediately reflect the new order, alias (for group providers), or `direct` fallback without reloading `GET /sub/{kind}/{token}`

#### Scenario: Unknown group or unreferenced inbound

- **WHEN** `GET /sub/{kind}/{token}/proxies/groups/{name}` requests a non-existent or static-only group, or `GET /sub/{kind}/{token}/proxies/inbounds/{id}` requests an inbound not referenced by a direct routing rule or wrapped ordered group in the effective config
- **THEN** the response is `404`
