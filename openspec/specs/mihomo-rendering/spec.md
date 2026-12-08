# Mihomo Rendering Spec

## Purpose

How a stored mihomo config plus one subscriber's live proxies become the YAML the client
downloads. A per-subscriber resolver turns each typed `PolicyRef` into a concrete proxy name:
built-in policies map to their constant, inbound references map to the subscriber's matching
proxy, group references map to the group name. References the subscriber cannot satisfy are
dropped silently, and an empty group degrades to `DIRECT` on the client. The base YAML preamble
is preserved and the generated sections (`proxies`, `proxy-groups`, `rules`, `rule-providers`,
`sub-rules`) are appended.
## Requirements
### Requirement: Resolve policy references per subscriber

Rendering SHALL resolve each `PolicyRef` against the subscriber's own proxies and the config's
groups/providers: built-in kinds to their uppercase constant, an inbound reference to the
subscriber's proxy for that inbound, a group reference to the group name.

#### Scenario: Built-in policy

- **WHEN** a reference is a built-in policy (e.g. `direct`, `reject`)
- **THEN** it renders to the corresponding policy name, which is always available

#### Scenario: Inbound available to the subscriber

- **WHEN** a reference points to an inbound the subscriber has a proxy for
- **THEN** it renders to that proxy's name

### Requirement: Drop unavailable references

Rendering SHALL omit a member or rule whose inbound, group, or provider reference cannot be
resolved for the subscriber, rather than emitting a dangling name.

#### Scenario: Inbound not available

- **WHEN** a member or rule references an inbound the subscriber has no proxy for
- **THEN** that member/rule is omitted from the rendered YAML

#### Scenario: Subscriber with no proxies

- **WHEN** the subscriber has no proxies at all
- **THEN** every inbound reference drops, leaving groups empty

### Requirement: Empty group degrades to DIRECT

Rendering SHALL emit a proxy group with no remaining members as an empty group, which the mihomo
client treats as `DIRECT`.

#### Scenario: All members dropped

- **WHEN** every member of a group resolves to an unavailable inbound
- **THEN** the group is rendered with no members (the client falls back to `DIRECT`)

### Requirement: Preserve base YAML and append generated sections

Rendering SHALL keep the operator's base YAML preamble and append the generated `proxies`,
`proxy-groups`, `rules`, `rule-providers`, and `sub-rules` sections.

#### Scenario: Base preserved, generated appended

- **WHEN** a config with a base YAML preamble is rendered
- **THEN** the output contains the base YAML plus the generated sections, with no generated key duplicated in the base

### Requirement: Generated UDP rejection rules

Each proxy SHALL include an explicit UDP flag. A config MAY request generated rejection rules for UDP skipped by group and inbound targets. Rules SHALL retain order, per-subscriber filtering and no-resolve semantics.

#### Scenario: Generated UDP rejection rules

- **WHEN** a selector chooses a TCP-only VLESS proxy
- **THEN** matching UDP is rejected before the next operator rule. Choosing DIRECT or Hysteria2 permits UDP.

### Requirement: Render options on nested matchers

Subscription YAML SHALL put `no-resolve` inside the parentheses of the child matcher that carries it.

#### Scenario: Render an OR with an IP rule-set

- **WHEN** an OR combines a domain rule-set with an IP rule-set carrying `no-resolve`
- **THEN** the generated rule has the shape `OR,((RULE-SET,domain),(RULE-SET,ip,no-resolve)),DIRECT` for a DIRECT target

### Requirement: Optional hidden GLOBAL group

A profile SHALL optionally hide GLOBAL in clients that honor the hidden flag. Existing profiles SHALL default to the option being off.

#### Scenario: Enable with an implicit GLOBAL

- **WHEN** the setting is enabled and no explicit GLOBAL group exists
- **THEN** the rendered subscription contains a hidden GLOBAL selector with DIRECT, REJECT, the subscriber's proxies and the rendered groups in order

#### Scenario: Enable with an explicit GLOBAL

- **WHEN** the setting is enabled and the profile defines GLOBAL
- **THEN** that group retains its type and members and gains the hidden flag

### Requirement: Render authored rule-providers as classical text

Rendering SHALL emit an authored rule-provider as a `classical`/`text` HTTP provider pointing at the subscriber's per-token `/sub/mihomo/{token}/rules/{name}` URL with a digest-scoped local `path`, and `RenderAuthoredProvider` SHALL format its matcher tree as one target-less rule per line (including `,no-resolve` on IP matchers when enabled at any depth and parenthesized `TYPE,((child),...)` on logical matchers).

#### Scenario: Authored provider declaration and payload

- **WHEN** a config with an authored rule-provider is rendered for a subscriber token
- **THEN** `rule-providers` points at `/sub/mihomo/{token}/rules/{name}` with `behavior: classical` and `format: text`, and the provider payload renders each matcher line without a routing target
