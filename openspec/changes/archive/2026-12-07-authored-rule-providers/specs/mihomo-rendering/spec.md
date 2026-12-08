## ADDED Requirements

### Requirement: Render authored rule-providers as classical text

Rendering SHALL emit an authored rule-provider as a `classical`/`text` HTTP provider pointing at the subscriber's per-token `/sub/mihomo/{token}/rules/{name}` URL with a digest-scoped local `path`, and `RenderAuthoredProvider` SHALL format its matcher tree as one target-less rule per line (including `,no-resolve` on top-level IP matchers when enabled and parenthesized `TYPE,((child),...)` on logical matchers).

#### Scenario: Authored provider declaration and payload

- **WHEN** a config with an authored rule-provider is rendered for a subscriber token
- **THEN** `rule-providers` points at `/sub/mihomo/{token}/rules/{name}` with `behavior: classical` and `format: text`, and the provider payload renders each matcher line without a routing target
