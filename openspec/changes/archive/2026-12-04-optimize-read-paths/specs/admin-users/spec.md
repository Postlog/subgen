## ADDED Requirements

### Requirement: Bounded panel observations for directory navigation

The Users page SHALL revalidate directory assignments on navigation. All readers SHALL share a complete panel observation for up to 15 seconds or a partial one for up to three seconds. The first read after expiry or explicit invalidation SHALL start a new poll. Concurrent readers SHALL share that poll.

#### Scenario: A client is removed directly in 3x-ui

- **WHEN** a panel client is removed outside subgen after a complete observation
- **THEN** the next Users read after the 15-second window reports the missing binding if the panel is reachable

#### Scenario: Return after a profile grant

- **WHEN** an administrator returns to Users after an inbound grant or a partially successful user write
- **THEN** the directory reads current assignments and its panel observation is refreshed
