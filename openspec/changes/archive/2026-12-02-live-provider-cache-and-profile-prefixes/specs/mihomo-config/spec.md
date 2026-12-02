## MODIFIED Requirements

### Requirement: Config-scoped subscription names

The editor and subscription SHALL resolve an inbound by its override in the active config, falling back to its fleet name when no override exists.

#### Scenario: Personal names

- **WHEN** a personal config is cloned and its inbound alias is changed
- **THEN** the user's proxy declaration, routing targets and group members use that name and the base config retains its own mapping

#### Scenario: Unassigned inbound

- **WHEN** the operator edits a personal config
- **THEN** unassigned inbounds remain visible as unavailable options in group and rule selectors and existing references are preserved

#### Scenario: Assigned aliases and alphabetical lists

- **WHEN** an operator edits aliases in a personal config
- **THEN** the table shows only assigned inbounds sorted by Subgen name and saving preserves existing overrides for hidden inbounds
- **AND** the base alias table lists all inbounds and policy pickers sort by displayed name

#### Scenario: An alias is reused

- **WHEN** two configs use the same subscription name
- **THEN** each config can be saved independently
- **AND** a name collision inside one config identifies the conflicting name and whether it is used by another inbound, a proxy group or a built-in action


## ADDED Requirements

### Requirement: Insert editable items at the top

The editor SHALL prepend new rules, nested conditions, groups, members and providers so the operator can immediately drag them into place.

#### Scenario: Prepend and reorder

- **WHEN** an operator adds a provider, moves it and saves
- **THEN** its position survives reopening the editor and references to other providers still resolve correctly
