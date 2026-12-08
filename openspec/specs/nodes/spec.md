# Nodes Spec

## Purpose

The registry of VPN nodes and their inbounds. A node carries its public VPN host and the
coordinates of its 3x-ui panel; each node owns one or more inbounds identified by port. Node and
inbound shapes are validated in the service with sentinel errors mapped to typed `4xx`;
uniqueness and referential integrity are enforced by the database. Inbounds are referenced by
numeric id everywhere except when matching the external 3x-ui inbound by port.
## Requirements
### Requirement: List nodes

`GET /admin/api/nodes` SHALL return all nodes with their panel coordinates and inbounds.

#### Scenario: Nodes returned with inbounds

- **WHEN** `GET /admin/api/nodes` is called
- **THEN** the response is `200` with `{ nodes }`, each node carrying `id`, `name`, `vpnHost`, `panelBaseURL`, `panelBasePath`, and its `inbounds` (each `id`, `name`, `port`)

### Requirement: Save node with field validation

`POST /admin/api/nodes/save` SHALL create a node when no id is given and update it otherwise, validating every field in the service and mapping each failure to a `400`. Changing `panelBaseURL` or `panelBasePath` on an existing node without supplying a new `token` MUST be rejected to prevent sending the stored 3x-ui Bearer token to another host.

#### Scenario: Edit Hysteria2 credentials

- **WHEN** an operator opens a node for editing
- **THEN** `GET /admin/api/nodes` returns the stored Hysteria2 `password` and `obfsPassword` values (since they are client-facing YAML parameters) while keeping the 3x-ui API `token` write-only
- **WHEN** the operator saves an existing Hysteria2 inbound with either password blank
- **THEN** the stored value for that inbound is retained and each supplied password is replaced independently
- **AND** disabling obfuscation clears its password, while enabling it requires a password
- **AND** new Hysteria2 inbounds and conversions from VLESS require fresh credentials

#### Scenario: Panel URL change requires new token

- **WHEN** an existing node is saved with a different `panelBaseURL` or `panelBasePath` and an empty `token`
- **THEN** the API returns HTTP `400` and does not forward the stored panel token to the new URL

### Requirement: Delete node guarded by references

`POST /admin/api/nodes/delete` SHALL delete a node and MUST refuse when any inbound is still
referenced by a user or a routing rule.

#### Scenario: Node not found

- **WHEN** the id does not match any node
- **THEN** the response is `400` reporting the node was not found (`entity.ErrNodeNotFound`)

#### Scenario: Inbound still referenced

- **WHEN** an inbound of the node is still referenced by a user connection or a rule/member (FK RESTRICT)
- **THEN** the response is `400` reporting the node is in use (`entity.ErrInboundReferenced`) and nothing is deleted

#### Scenario: Successful deletion

- **WHEN** the node exists and none of its inbounds are referenced
- **THEN** the response is `200` with a confirmation message and the node is removed

### Requirement: Capture VLESS settings when registering an inbound

The node editor SHALL default new VLESS inbounds to import by port from the configured 3x-ui panel and SHALL also accept manual connection parameters.

#### Scenario: Save imported inbounds

- **WHEN** a node save requests one or more imports
- **THEN** Subgen reads the inbound list once and stores each matching VLESS transport, security and default client flow in the same node transaction
- **AND** if the panel is unavailable, the port is missing or settings are unusable, the save fails without changing the node

#### Scenario: Save manual settings

- **WHEN** all new VLESS inbounds use manual settings
- **THEN** subgen skips the inbound list request and reopening the editor exposes the saved public parameters
- **AND** creating the node still checks the panel version, while editing manual settings on an existing node works offline

#### Scenario: VLESS over XHTTP with TLS

- **WHEN** an operator imports or manually enters an XHTTP inbound with TLS, ALPN `h2`, path `/xhttp` and mode `stream-one`
- **THEN** the subscription emits `network: xhttp`, the TLS settings and matching `xhttp-opts`; an optional XHTTP host is independent of TLS server name

### Requirement: Check panel compatibility at registration

Creating a node SHALL refresh the installed panel version and validate it with the same compatibility registry used by panel operations before writing to the database.

#### Scenario: Unsupported or unreadable panel

- **WHEN** a new node has an unsupported version or the authenticated version check fails
- **THEN** the API rejects registration and the node is absent from the registry
- **AND** an unsupported version reports the detected version when available and the required minimum version

### Requirement: Inbound UDP support

VLESS inbounds SHALL default to UDP enabled and allow operators to change that value. Hysteria2 SHALL always use UDP enabled.

#### Scenario: Inbound UDP support

- **WHEN** an older client omits UDP on a VLESS update
- **THEN** the stored value is preserved.

#### Scenario: Explicitly disabled UDP on Hysteria2

- **WHEN** a node save requests `udp: false` for Hysteria2
- **THEN** the API returns HTTP 400 before persisting the node

