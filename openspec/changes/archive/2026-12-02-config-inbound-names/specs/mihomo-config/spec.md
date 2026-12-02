## ADDED Requirements

### Requirement: Config-scoped subscription names

The editor and subscription SHALL resolve an inbound by its override in the active config, falling back to its fleet name when no override exists.

#### Scenario: Personal names

- **WHEN** a personal config is cloned and its inbound alias is changed
- **THEN** the user's proxy declaration, routing targets and group members use that name and the base config retains its own mapping

#### Scenario: Unassigned inbound

- **WHEN** the operator edits a personal config
- **THEN** unassigned inbounds remain visible as unavailable options in group and rule selectors and existing references are preserved
