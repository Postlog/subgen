# Rule-Provider Mirror Spec

## Purpose

subgen can mirror upstream rule-provider files so clients fetch them from subgen instead of the
origin. The mirror resolves the live catalog and caches downloaded bytes by source URL.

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

The mirror SHALL fetch a source on its first request and refresh on the first request after its cache TTL expires. Concurrent requests for the same source SHALL share a download.

#### Scenario: Upstream outage

- **WHEN** a refresh fails or yields an empty file
- **THEN** the mirror serves the last successful download for that source, or returns a server error if none exists

### Requirement: Mirror set covers all configs

The mirror SHALL resolve saved config changes on the next request. Generated mirror URLs SHALL identify their config. Legacy URLs SHALL resolve the base first, then the earliest matching personal config.

#### Scenario: Replace or disable a provider on a running server

- **WHEN** an operator replaces a mirror's source URL or disables mirroring
- **THEN** its scoped URL returns the new source's bytes or a 404, respectively

#### Scenario: Configs use the same filename for different sources

- **WHEN** two configs publish different providers with the same filename
- **THEN** each generated URL serves its config's source and each source has a distinct Mihomo cache path
