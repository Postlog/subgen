# Rule-Provider Mirror Spec

## Purpose

subgen can mirror upstream rule-provider files so clients fetch them from subgen instead of the
<<<<<<< HEAD
origin. The mirror resolves the live catalog and keeps a local file per source URL and format.
=======
origin. The mirror resolves the live catalog and caches downloaded bytes by source URL.
>>>>>>> 1e9f472 (Index subscription reads and share current admin panel observations)
## Requirements
### Requirement: Serve mirrored files

`GET /rules/{file}` SHALL return a mirrored file's bytes with `X-Content-Type-Options: nosniff`,
and `404` when the file is not in the mirror.

#### Scenario: File present

- **WHEN** `GET /rules/{file}` requests a file held in the mirror
- **THEN** the response is `200` with the file bytes and `X-Content-Type-Options: nosniff`

#### Scenario: File absent

- **WHEN** the requested file is not in the mirror
- **THEN** the response is `404`

### Requirement: Refresh on demand and retain the last successful download

For an enabled mapping the API SHALL immediately serve the local file regardless of its age. Only a missing copy SHALL trigger an on-demand download. Concurrent writers for the same source and format SHALL share a download and publish only a complete, format-checked file. Successful copies SHALL survive process restarts.

#### Scenario: Serve a stale file during refresh or an outage

- **WHEN** a local file exists and the origin is slow, invalid or unavailable
- **THEN** the API returns the last published bytes without waiting for or contacting the origin

#### Scenario: No usable first download

- **WHEN** an enabled provider has no local copy and its first download fails validation or the origin is unavailable
- **THEN** the API returns 503 and concurrent callers share a short retry backoff

### Requirement: Mirror set covers all configs

The mirror SHALL resolve saved config changes on the next request. Generated mirror URLs SHALL identify their config. Legacy URLs SHALL resolve the base first, then the earliest matching personal config.

#### Scenario: Replace or disable a provider on a running server

- **WHEN** an operator replaces a mirror's source URL or disables mirroring
- **THEN** its scoped URL returns the new source's bytes or a 404, respectively

#### Scenario: Configs use the same filename for different sources

- **WHEN** two configs publish different providers with the same filename
- **THEN** each generated URL serves its config's source and each source has a distinct Mihomo cache path

<<<<<<< HEAD
### Requirement: Scheduled mirror refresh

A separate Docker cron service SHALL invoke a one-shot refresh every five minutes. Each run SHALL check only enabled mirrors, prefetch missing files and refresh files whose configured TTL has expired. A failed refresh SHALL retain the previous file and allow other sources to refresh.

#### Scenario: A provider is missing or due

- **WHEN** cron runs and a shared source is missing or due under its shortest configured TTL
- **THEN** it fetches the source once and publishes valid contents atomically

#### Scenario: All files are fresh

- **WHEN** cron runs and every active mirror is within its TTL
- **THEN** the job finishes without contacting any origin
=======
### Requirement: Reuse a committed mirror catalog

A warm mirror lookup SHALL check a committed revision independently of catalog size. Catalog reloads SHALL preserve scope, legacy precedence and bytes of sources still referenced.

#### Scenario: Remove the last reference

- **WHEN** a provider or its owning config is removed
- **THEN** the next lookup sees the committed catalog and the removed source is evicted
>>>>>>> 1e9f472 (Index subscription reads and share current admin panel observations)
