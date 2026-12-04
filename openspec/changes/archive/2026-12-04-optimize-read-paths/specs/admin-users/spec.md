## ADDED Requirements

### Requirement: Bounded panel observations for directory navigation

The Users page SHALL revalidate directory assignments on navigation. Requests opting into cached panel observations SHALL share a complete observation for up to 15 seconds or a partial one for up to three seconds. Explicit live reads SHALL bypass completed observations.

#### Scenario: Return after a profile grant

- **WHEN** an administrator returns to Users after an inbound grant or a partially successful user write
- **THEN** the directory reads current assignments and its panel observation is refreshed
