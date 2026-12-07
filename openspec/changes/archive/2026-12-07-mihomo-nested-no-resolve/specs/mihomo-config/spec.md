## ADDED Requirements

### Requirement: Author nested matcher options

The rule catalog SHALL offer `PROCESS-PATH-REGEX` as a value-taking matcher. The editor SHALL offer `no-resolve` for supported matchers at any depth, and the config API SHALL preserve the flag on save and read.

#### Scenario: IP rule-set option inside a logical rule

- **WHEN** an operator enables `no-resolve` on a `RULE-SET` child of an `OR` and saves the config
- **THEN** reading the config returns the flag on that child
