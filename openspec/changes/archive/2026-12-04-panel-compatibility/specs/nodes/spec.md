## ADDED Requirements

### Requirement: Check panel compatibility at registration

Creating a node SHALL refresh the installed panel version and validate it with the same compatibility registry used by panel operations before writing to the database.

#### Scenario: Unsupported or unreadable panel

- **WHEN** a new node has an unsupported version or the authenticated version check fails
- **THEN** the API rejects registration and the node is absent from the registry
- **AND** an unsupported version reports the detected version when available and the required minimum version

## MODIFIED Requirements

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
