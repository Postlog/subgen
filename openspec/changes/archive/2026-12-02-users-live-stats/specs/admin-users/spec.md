## ADDED Requirements

### Requirement: Progressive user directory

The Users page SHALL display stored users before loading live traffic, poll panels concurrently with a three-second deadline and identify unreachable nodes.

#### Scenario: One panel times out

- **WHEN** a panel times out and another panel reports traffic
- **THEN** the directory remains visible and the row displays available traffic marked partial for a user bound to both panels

#### Scenario: A client is missing

- **WHEN** a responding panel has no client for the selected connection
- **THEN** the missing-client warning appears in the row and in the user editor

#### Scenario: Confirm deletion

- **WHEN** the operator opens the user deletion dialog
- **THEN** deletion requires entering the exact username
