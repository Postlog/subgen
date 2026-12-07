## ADDED Requirements

### Requirement: Inspect subscription clients

The subscription dialog SHALL open on Links. Its Info tab SHALL show the effective All or Custom profile, its revision, and each observed user agent and hardware ID pair with its delivered revision and fetch time.

#### Scenario: Inspect a subscription

- **WHEN** an administrator opens Info in the Subscription column
- **THEN** the directory shows "No fetches yet" below Info for an empty history, the outdated count when any client is behind, and only the button when all observed clients are current
- **AND** Links is selected and offers the user's copyable links
- **AND** selecting Info shows the observed clients, or an empty state, with a toggle for raw user agents
- **AND** deleting the user removes their stored observations

#### Scenario: Delete client records from Info

- **WHEN** an administrator deletes one record or confirms clearing all records for the selected user
- **THEN** the client list and directory count reflect the remaining Mihomo observations
- **AND** a later fetch with a deleted pair records it again

#### Scenario: Inspect the selected config

- **WHEN** the administrator opens, switches or saves a profile in Mihomo Config
- **THEN** the Config heading shows the saved revision of the selected profile as vN
