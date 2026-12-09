# Subscription Delivery Spec

## Purpose

The public subscription endpoint clients poll: `GET /sub/{kind}/{token}`. The `kind` selects an
engine renderer from a registry; the `token` is an HMAC over the user's `subId`. The handler
resolves the token to a service-owned user, picks that user's custom config for the kind (or the
base), renders it for the user's assigned proxies, and returns the YAML with the metadata headers
mihomo/Clash clients consume. The path is engine-generic: adding an engine is one renderer
registration, no handler change.
## Requirements
### Requirement: Engine-generic subscription route

`GET /sub/{kind}/{token}` SHALL validate `kind` against the renderer registry and render through
the matching engine, returning `404` for an unknown kind.

#### Scenario: Known kind

- **WHEN** `kind` matches a registered engine renderer
- **THEN** the request is rendered by that engine

#### Scenario: Unknown kind

- **WHEN** `kind` has no registered renderer
- **THEN** the response is `404`

### Requirement: Token resolves to a service-owned user

The handler SHALL accept the token only if it HMAC-matches the `subId` of a user owned by the
service, returning `404` otherwise.

#### Scenario: Valid token

- **WHEN** the token has an indexed digest and matches a service-owned user's `subId` under the configured secret
- **THEN** that user is selected for rendering

#### Scenario: Unmatched token

- **WHEN** the token matches no service-owned user
- **THEN** the response is `404`

#### Scenario: Client provisioned directly on a panel

- **WHEN** a token would correspond to a client created directly on a panel (not via the service)
- **THEN** it is not served (only service-owned users are matched)

### Requirement: Custom-else-base config selection

The handler SHALL render the user's custom config for the requested kind when it exists, and
otherwise the base config.

#### Scenario: User has a custom

- **WHEN** the resolved user has a custom config for the kind
- **THEN** that custom config is rendered

#### Scenario: User has no custom

- **WHEN** the resolved user has no custom config for the kind
- **THEN** the base config is rendered

### Requirement: Subscription metadata headers

A successful subscription response SHALL carry the client-facing metadata headers:
profile update interval, base64 profile title, content-disposition filename, and the user-info
traffic line when observed.

#### Scenario: Headers present on success

- **WHEN** a subscription is served successfully
- **THEN** the response includes `Profile-Update-Interval` (hours), a base64 `Profile-Title`, a `Content-Disposition` filename, and a `Subscription-Userinfo` line when complete counters are available
- **AND** the body is the rendered engine config

#### Scenario: Personalized profile metadata

- **WHEN** the configured title and filename prefixes are `Freedom for` and `freedom_for` and the subscriber is `postlog`
- **THEN** the header and installation link use `Freedom for postlog` and the download filename is `freedom_for_postlog.yaml`
- **AND** an extension typed in the filename prefix remains literal

### Requirement: Render provisioned bindings locally

A subscription SHALL render assigned VLESS inbounds from stored transport settings and successfully provisioned client credentials whenever available.

#### Scenario: Panel outage after provisioning

- **WHEN** all assigned bindings are stored and the panel API is unavailable
- **THEN** Subgen renders the configured proxies with the provisioned UUID and flow without calling a panel
- **AND** traffic metadata is omitted when no complete observation is available

#### Scenario: Mixed local and legacy assignments

- **WHEN** some legacy VLESS assignments lack settings or a client credential
- **THEN** Subgen queries only the panels for those assignments and includes locally available proxies even if every legacy lookup fails

### Requirement: Indexed subscription token resolution

An existing link SHALL resolve to its owner by an indexed digest without scanning unrelated users. New users SHALL receive a digest in the creation transaction. Previously issued links SHALL resolve after a manual digest backfill under the same secret.

#### Scenario: An existing user is awaiting manual backfill

- **WHEN** a request supplies a valid token for a user whose digest is NULL
- **THEN** the service returns 404

#### Scenario: Delete or rotate credentials

- **WHEN** the user is deleted or the server starts with a new secret
- **THEN** the old token returns 404

### Requirement: Record subscription client headers

Subgen SHALL record distinct User-Agent and X-HWID pairs for the resolved owner of a successfully rendered subscription. The generated Clash Mi installation link SHALL include `xhwid=true`.

#### Scenario: Repeated refreshes with optional headers

- **WHEN** a client fetches the same subscription repeatedly and supplies either or both headers
- **THEN** each distinct pair is retained once for that user, with an empty value for an absent header; requests with both headers absent share one anonymous pair
- **AND** a failure to record observations still allows the rendered profile to be served

#### Scenario: A new pair exceeds the history limit

- **WHEN** adding a pair would exceed 32 distinct pairs for one user and engine
- **THEN** the insertion and eviction of the least recently fetched pairs commit together
- **AND** fetching an existing pair refreshes its revision and time without consuming a slot

#### Scenario: An editor revision is served

- **WHEN** a client fetches its effective profile
- **THEN** its observation records the served config identity, revision, canonical rendered delivery digest and fetch time
- **AND** a concurrent save cannot acknowledge an unseen revision

#### Scenario: Save or clone a profile

- **WHEN** a different decoded draft is saved
- **THEN** the profile revision advances atomically with the save
- **AND** repeating the same save keeps its revision, and editing a base leaves existing personal revisions independent

### Requirement: Authored rule-provider endpoint

`GET /sub/{kind}/{token}/rules/{name}` SHALL resolve the subscription token to its service-owned user and effective config without querying panel observations, and serve the named authored rule-provider as classical text with `X-Content-Type-Options: nosniff`.

#### Scenario: Authored provider served live

- **WHEN** the token resolves and `name` is an authored rule-provider of the subscriber's effective config
- **THEN** the response is `200` with the classical-text matcher list and `X-Content-Type-Options: nosniff`

#### Scenario: Unknown token, kind, or non-authored provider

- **WHEN** the kind or token does not resolve, or `name` is absent or belongs to an `external` rule-provider
- **THEN** the response is `404`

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
