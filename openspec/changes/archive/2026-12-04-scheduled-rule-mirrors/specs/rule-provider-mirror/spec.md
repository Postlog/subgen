## MODIFIED Requirements

### Requirement: Refresh on demand and retain the last successful download

For an enabled mapping the API SHALL immediately serve the local file regardless of its age. Only a missing copy SHALL trigger an on-demand download. Concurrent writers for the same source and format SHALL share a download and publish only a complete, format-checked file. Successful copies SHALL survive process restarts.

#### Scenario: Serve a stale file during refresh or an outage

- **WHEN** a local file exists and the origin is slow, invalid or unavailable
- **THEN** the API returns the last published bytes without waiting for or contacting the origin

#### Scenario: No usable first download

- **WHEN** an enabled provider has no local copy and its first download fails validation or the origin is unavailable
- **THEN** the API returns 503 and concurrent callers share a short retry backoff

## ADDED Requirements

### Requirement: Scheduled mirror refresh

A separate Docker cron service SHALL invoke a one-shot refresh every five minutes. Each run SHALL check only enabled mirrors, prefetch missing files and refresh files whose configured TTL has expired. A failed refresh SHALL retain the previous file and allow other sources to refresh.

#### Scenario: A provider is missing or due

- **WHEN** cron runs and a shared source is missing or due under its shortest configured TTL
- **THEN** it fetches the source once and publishes valid contents atomically

#### Scenario: All files are fresh

- **WHEN** cron runs and every active mirror is within its TTL
- **THEN** the job finishes without contacting any origin
