## ADDED Requirements

### Requirement: Explicit deployment migration

Compose SHALL run a one-shot migration service against the same database as the API and cron. Both long-lived services SHALL start only after the migration service exits successfully. Opening a repository connection SHALL NOT apply schema migrations.

#### Scenario: Successful deployment

- **WHEN** a deployment starts with an empty database or with pending migrations
- **THEN** the migration service applies the pending files before the API and cron start

#### Scenario: Failed migration and retry

- **WHEN** a migration fails
- **THEN** the deployment returns a failure and neither the API nor cron starts
- **AND** a later successful deployment resumes using the recorded migration history
