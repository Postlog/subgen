## ADDED Requirements

### Requirement: Optional hidden GLOBAL group

A profile SHALL optionally hide GLOBAL in clients that honor the hidden flag. Existing profiles SHALL default to the option being off.

#### Scenario: Enable with an implicit GLOBAL

- **WHEN** the setting is enabled and no explicit GLOBAL group exists
- **THEN** the rendered subscription contains a hidden GLOBAL selector with DIRECT, REJECT, the subscriber's proxies and the rendered groups in order

#### Scenario: Enable with an explicit GLOBAL

- **WHEN** the setting is enabled and the profile defines GLOBAL
- **THEN** that group retains its type and members and gains the hidden flag
