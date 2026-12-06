## ADDED Requirements

### Requirement: Inbound UDP support

VLESS inbounds SHALL default to UDP enabled and allow operators to change that value. Hysteria2 SHALL always use UDP enabled.

#### Scenario: Inbound UDP support

- **WHEN** an older client omits UDP on a VLESS update
- **THEN** the stored value is preserved.

#### Scenario: Explicitly disabled UDP on Hysteria2

- **WHEN** a node save requests `udp: false` for Hysteria2
- **THEN** the API returns HTTP 400 before persisting the node
