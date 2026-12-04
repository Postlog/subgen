## ADDED Requirements

### Requirement: Publish observations in order

Overlapping readers SHALL share a poll. A poll superseded by a management write SHALL NOT replace a newer snapshot. A partial observation SHALL NOT replace complete subscription counters.

#### Scenario: Old poll completes last

- **WHEN** an invalidated poll completes after its replacement
- **THEN** the newer counters remain visible, including legitimate counter resets
