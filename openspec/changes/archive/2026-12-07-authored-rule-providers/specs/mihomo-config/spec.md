## ADDED Requirements

### Requirement: Rule-provider source (external or authored)

A rule-provider SHALL carry a typed `source`: `external` (an upstream URL, optionally mirrored) or `authored` (an operator-edited matcher list served by Subgen as classical text). An `external` provider requires a non-empty URL, known behavior, and known format. An `authored` provider MUST carry no URL and at least one valid target-less matcher (leaf matchers with optional top-level `no-resolve` on IP types, or recursive `AND`/`OR`/`NOT` conditions, and never `MATCH` or `RULE-SET`). Cloning or copying a provider across config scopes SHALL preserve its source and matcher tree.

#### Scenario: Valid authored provider

- **WHEN** a provider with `source: authored`, no URL, and a non-empty tree of valid target-less matchers is saved
- **THEN** the response is `200` and the provider is persisted with `behavior: classical`, `format: text`, and its matcher tree

#### Scenario: Invalid authored provider

- **WHEN** an authored provider sets a URL, carries no matchers, includes `MATCH` or `RULE-SET`, sets a target, or sets `no-resolve` on an unsupported or nested matcher
- **THEN** the response is `400` reporting that specific validation error
