## MODIFIED Requirements

### Requirement: Build per-subscriber proxies from enabled clients

Fleet assembly SHALL produce one proxy per enabled client per inbound it appears on, grouped into
a subscriber by `subId`, with the proxy named by the inbound label.

#### Scenario: Enabled client becomes a proxy

- **WHEN** an enabled client with a `subId` is present on an enabled inbound
- **THEN** a proxy is created for it under that inbound, named exactly after the inbound, carrying the client's uuid/flow and stream settings
- **AND** the proxy is grouped under the subscriber identified by the client's `subId`

#### Scenario: Disabled inbound yields no proxies

- **WHEN** a panel inbound is disabled
- **THEN** no proxies are produced from it
