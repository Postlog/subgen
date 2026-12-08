## ADDED Requirements

### Requirement: Authored rule-provider endpoint

`GET /sub/{kind}/{token}/rules/{name}` SHALL resolve the subscription token to its service-owned user and effective config without querying panel observations, and serve the named authored rule-provider as classical text with `X-Content-Type-Options: nosniff`.

#### Scenario: Authored provider served live

- **WHEN** the token resolves and `name` is an authored rule-provider of the subscriber's effective config
- **THEN** the response is `200` with the classical-text matcher list and `X-Content-Type-Options: nosniff`

#### Scenario: Unknown token, kind, or non-authored provider

- **WHEN** the kind or token does not resolve, or `name` is absent or belongs to an `external` rule-provider
- **THEN** the response is `404`
