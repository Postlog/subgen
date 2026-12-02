## ADDED Requirements

### Requirement: Render provisioned bindings locally

A subscription SHALL render assigned VLESS inbounds from stored transport settings and successfully provisioned client credentials whenever available.

#### Scenario: Panel outage after provisioning

- **WHEN** all assigned bindings are stored and the panel API is unavailable
- **THEN** Subgen renders the configured proxies with the provisioned UUID and flow without calling a panel
- **AND** traffic metadata is omitted when no complete observation is available

#### Scenario: Mixed local and legacy assignments

- **WHEN** some legacy VLESS assignments lack settings or a client credential
- **THEN** Subgen queries only the panels for those assignments and includes locally available proxies even if every legacy lookup fails

## MODIFIED Requirements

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
