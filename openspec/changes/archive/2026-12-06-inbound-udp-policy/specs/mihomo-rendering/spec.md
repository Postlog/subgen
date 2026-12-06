## ADDED Requirements

### Requirement: Generated UDP rejection rules

Each proxy SHALL include an explicit UDP flag. A config MAY request generated rejection rules for UDP skipped by group and inbound targets. Rules SHALL retain order, per-subscriber filtering and no-resolve semantics.

#### Scenario: Generated UDP rejection rules

- **WHEN** a selector chooses a TCP-only VLESS proxy
- **THEN** matching UDP is rejected before the next operator rule. Choosing DIRECT or Hysteria2 permits UDP.
