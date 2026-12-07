## ADDED Requirements

### Requirement: Proxy group member aliases

A profile SHALL support optional aliases on proxy group members. A resolved alias SHALL appear in the parent and identify a hidden single-member select pointing to the original target.

#### Scenario: Aliased member

- **WHEN** a subscriber has access to a member with an alias
- **THEN** the alias occupies the original position and routes through the resolved member

#### Scenario: Filtered member

- **WHEN** a subscriber lacks the referenced inbound
- **THEN** both the member and its hidden selector are omitted
