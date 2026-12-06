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

`POST /admin/api/nodes/save` SHALL create a node when no id is given and update it otherwise,
validating every field in the service and mapping each failure to a `400`.

#### Scenario: Create vs update

- **WHEN** the request has no id (or id `0`)
- **THEN** a new node is created; **WHEN** the id is positive, the existing node is updated
- **AND** on success the response is `200` with a confirmation message

#### Scenario: Inputs trimmed and blank inbound rows skipped

- **WHEN** a save includes surrounding whitespace and inbound rows with port `0`
- **THEN** string fields are trimmed and the blank inbound rows are ignored

#### Scenario: Edit Hysteria2 credentials

- **WHEN** an operator opens a node for editing
- **THEN** both Hysteria2 passwords are omitted from the node list response
- **WHEN** the operator saves an existing Hysteria2 inbound with either password blank
- **THEN** the stored value for that inbound is retained and each supplied password is replaced independently
- **AND** disabling obfuscation clears its password, while enabling it requires a password
- **AND** new Hysteria2 inbounds and conversions from VLESS require fresh credentials

#### Scenario: Invalid node fields

- **WHEN** the node name, VPN host, panel base URL, or panel base path is malformed
- **THEN** the response is `400` reporting the specific field (node name / host / panel URL / base path)

#### Scenario: Inbound list and inbound fields

- **WHEN** the node has no inbounds, or an inbound has an invalid name or a port outside 1–65535
- **THEN** the response is `400` reporting the specific inbound validation error

#### Scenario: Per-node inbound uniqueness

- **WHEN** two inbounds on the node share a name or a port
- **THEN** the response is `400` reporting the duplicate inbound name or port

#### Scenario: Preserve existing proxy labels on upgrade

- **WHEN** a store with existing inbounds is upgraded
- **THEN** each inbound keeps its ID and receives its exact former proxy label as its name, including the node name and hyphen
- **AND** subsequent node edits accept those names, including spaces and country flags

#### Scenario: Fleet-wide inbound names

- **WHEN** a node is created or edited with an inbound name used by another node
- **THEN** the save returns HTTP 409 and no changes are committed
- **AND** different nodes may use the same port

#### Scenario: Node name already taken

- **WHEN** the node name collides with another node
- **THEN** the response is `409` reporting the name is taken (`entity.ErrNodeNameTaken`)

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
