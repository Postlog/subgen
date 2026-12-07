## MODIFIED Requirements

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
