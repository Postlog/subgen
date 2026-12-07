## ADDED Requirements

### Requirement: Render options on nested matchers

Subscription YAML SHALL put `no-resolve` inside the parentheses of the child matcher that carries it.

#### Scenario: Render an OR with an IP rule-set

- **WHEN** an OR combines a domain rule-set with an IP rule-set carrying `no-resolve`
- **THEN** the generated rule has the shape `OR,((RULE-SET,domain),(RULE-SET,ip,no-resolve)),DIRECT` for a DIRECT target
