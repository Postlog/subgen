## ADDED Requirements

### Requirement: Base profile inbound access

The All editor SHALL show assigned users and total recipients for each inbound. Its audience consists of users without a personal Mihomo config. Pending VLESS bindings SHALL be excluded; legacy VLESS and static Hysteria2 assignments SHALL count.

#### Scenario: An inbound has no recipients

- **WHEN** an inbound has zero assigned users in a nonempty audience
- **THEN** it remains visible and disabled in group and rule pickers, and saved references are preserved
- **AND** an empty audience can still prepare a profile before creating users

#### Scenario: Grant access to profile users

- **WHEN** an operator confirms a grant for an inbound in All
- **THEN** eligible users gain that inbound without losing other assignments, credentials or profile drafts
- **AND** the editor reports confirmed and failed grants, refreshes coverage, and permits retry
- **AND** creating a user later does not inherit the one-time grant
