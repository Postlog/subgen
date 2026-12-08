## MODIFIED Requirements

### Requirement: Save config with full validation

`POST /admin/api/config/mihomo/save` SHALL decode and validate the whole config and persist it
atomically, mapping any validation failure to a `400` with a specific message; an absent `userId`
targets the base config and a positive `userId` targets that user's custom config.

#### Scenario: Base YAML guard

- **WHEN** the base YAML does not parse, or contains a generated key (`proxies`, `proxy-groups`, `proxy-providers`, `rules`, `rule-providers`, `sub-rules`)
- **THEN** the response is `400` reporting the invalid YAML or the generated key

#### Scenario: Profile validation

- **WHEN** the profile title or filename is empty, the filename contains `/`, `\`, or control characters, the update interval is not a positive number, or the nodes refresh interval (`proxiesInterval`) is not a positive number of seconds
- **THEN** the response is `400` reporting that specific profile error
