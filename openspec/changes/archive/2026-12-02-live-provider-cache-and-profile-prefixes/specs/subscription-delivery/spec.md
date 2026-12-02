## MODIFIED Requirements

### Requirement: Subscription metadata headers

A successful subscription response SHALL carry the client-facing metadata headers:
profile update interval, base64 profile title, content-disposition filename, and the user-info
traffic line.

#### Scenario: Headers present on success

- **WHEN** a subscription is served successfully
- **THEN** the response includes `Profile-Update-Interval` (hours), a base64 `Profile-Title`, a `Content-Disposition` filename, and a `Subscription-Userinfo` line
- **AND** the body is the rendered engine config

#### Scenario: Personalized profile metadata

- **WHEN** the configured title and filename prefixes are `Freedom for` and `freedom_for` and the subscriber is `postlog`
- **THEN** the header and installation link use `Freedom for postlog` and the download filename is `freedom_for_postlog.yaml`
- **AND** an extension typed in the filename prefix remains literal
