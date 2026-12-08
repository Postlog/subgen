# Outbound Proxies Spec

## Purpose

subgen supports operator-managed outbound HTTP/HTTPS/SOCKS5 proxies stored in SQLite and edited live in the admin UI without restarting the service or cron jobs. Proxies route selected 3x-ui panel API calls and mirrored external rule-provider fetches through local tunnels or relay proxies.

## Requirements

### Requirement: Manage named outbound proxies in SQLite

Operators SHALL be able to create, edit, enable/disable, and delete named outbound proxies (`http://`, `https://`, `socks5://`, `socks5h://`) in the admin UI. Each proxy SHALL store zero or more assigned 3x-ui panels (`nodes.id`) and mirrored external rule providers (`(config_id, provider_name)`).

#### Scenario: Create and edit a proxy with targets

- **WHEN** an operator saves an outbound proxy with a unique name, a valid proxy URL, enabled state, and selected nodes and mirrored rule providers
- **THEN** the proxy and its target assignments persist in SQLite and take effect immediately on the next request without restarting the service or the mirror refresh cron

#### Scenario: Redact credentials in listings and reveal only on demand

- **WHEN** a proxy has a configured password
- **THEN** `GET /admin/api/proxies` and default `subgen_list_proxies` return bare `url`, `username`, `hasPassword`, and bullet-redacted `redactedUrl` (`user:•••••@host`) without the plaintext password
- **AND** the plaintext password is only returned on explicit admin request (`POST /admin/api/proxies/password` via the UI eye toggle, or `subgen_list_proxies(show_password=true)` under `mcp:admin`)
- **AND** changing the proxy endpoint on update without explicitly providing a password (or clearing it) is rejected rather than forwarding the saved password to a new host

#### Scenario: Test proxy reachability before saving

- **WHEN** an operator clicks `Test` next to the Proxy URL field in the Proxy dialog
- **THEN** `POST /admin/api/proxies/test` probes the entered URL (SOCKS5 greeting/auth handshake, HTTP TCP connect, or HTTPS TLS handshake) without persisting changes and reports either the latency or the failure reason

### Requirement: Random selection on overlapping target assignments

Multiple enabled outbound proxies MAY target the same 3x-ui panel or mirrored rule provider. On each outbound HTTP request, subgen SHALL pick one proxy uniformly at random from the target's enabled proxies. Disabled proxies SHALL be ignored. When no enabled proxy targets a destination, subgen SHALL connect directly (process `HTTP_PROXY`/`HTTPS_PROXY` environment variables are not read).

#### Scenario: Multiple enabled proxies assigned to one panel or mirrored provider

- **WHEN** two or more enabled proxies target the same 3x-ui panel or mirrored external rule provider
- **THEN** each outbound request to that target selects one of those enabled proxies at random

#### Scenario: All assigned proxies are disabled

- **WHEN** a target is only assigned to disabled proxies
- **THEN** outbound requests ignore the disabled proxies and connect directly

### Requirement: Synchronize panel proxy selection in the node editor

The node create/edit modal SHALL display the configured outbound proxies and allow selecting which proxies apply to that node, synchronized bidirectionally with the Proxy dialog. Creating a new node whose 3x-ui panel is unreachable directly SHALL use the selected enabled proxies for panel compatibility checks and VLESS import before the node row is persisted.

#### Scenario: Create a node behind a proxy

- **WHEN** an operator creates a new node and selects one or more enabled proxies in the node modal
- **THEN** the compatibility check and VLESS import route through the selected proxies and the node-to-proxy assignments are persisted atomically with the node

### Requirement: Synchronize proxy selection in the rule-provider editor

The rule-provider edit modal SHALL allow selecting outbound proxies for mirrored external rule providers directly in the Delivery section, synchronized bidirectionally with the Proxy dialog and persisted on config save without changing the client subscription revision. Probing the provider URL via Check SHALL use the currently selected proxies before saving.

#### Scenario: Assign proxies in the rule-provider modal

- **WHEN** an operator opens a mirrored external rule provider in the edit modal, selects one or more outbound proxies, and saves the config
- **THEN** the bindings persist in SQLite, appear in the Proxy dialog, and route mirror downloads and URL checks through the selected proxies

### Requirement: Only mirrored external rule providers are selectable

The Proxy dialog SHALL list only external rule providers with mirroring enabled (`source = 'external' AND mirror = 1`). Authored rule providers (served locally without upstream fetches) and non-mirrored external providers SHALL not appear as proxy targets.

#### Scenario: Authored and non-mirrored providers are excluded

- **WHEN** an operator opens the Proxy dialog
- **THEN** only mirrored external rule providers appear in the rule-provider target list
