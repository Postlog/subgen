## MODIFIED Requirements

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
