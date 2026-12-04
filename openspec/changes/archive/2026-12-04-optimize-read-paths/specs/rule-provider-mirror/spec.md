## ADDED Requirements

### Requirement: Reuse a committed mirror catalog

A warm mirror lookup SHALL check a committed revision independently of catalog size. Catalog reloads SHALL preserve scope, legacy precedence and bytes of sources still referenced.

#### Scenario: Remove the last reference

- **WHEN** a provider or its owning config is removed
- **THEN** the next lookup sees the committed catalog and the removed mapping returns 404
