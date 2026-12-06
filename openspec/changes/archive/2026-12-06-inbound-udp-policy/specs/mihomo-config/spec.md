## ADDED Requirements

### Requirement: Generate UDP rejection rules

The rules editor SHALL expose one opt-in setting per config. It defaults to off and is copied into newly cloned configurations.

#### Scenario: Generate UDP rejection rules

- **WHEN** saving a guarded config targeting a group with a reachable PASS member
- **THEN** the API reports a validation error. A standalone PASS rule remains valid.
