## ADDED Requirements

### Requirement: Capture VLESS settings when registering an inbound

The node editor SHALL default new VLESS inbounds to import by port from the configured 3x-ui panel and SHALL also accept manual connection parameters.

#### Scenario: Save imported inbounds

- **WHEN** a node save requests one or more imports
- **THEN** Subgen reads that panel once and stores each matching VLESS transport, security and default client flow in the same node transaction
- **AND** if the panel is unavailable, the port is missing or settings are unusable, the save fails without changing the node

#### Scenario: Save manual settings

- **WHEN** all new VLESS inbounds use manual settings
- **THEN** saving the node requires no panel request and reopening the editor exposes the saved public parameters

#### Scenario: VLESS over XHTTP with TLS

- **WHEN** an operator imports or manually enters an XHTTP inbound with TLS, ALPN `h2`, path `/xhttp` and mode `stream-one`
- **THEN** the subscription emits `network: xhttp`, the TLS settings and matching `xhttp-opts`; an optional XHTTP host is independent of TLS server name
