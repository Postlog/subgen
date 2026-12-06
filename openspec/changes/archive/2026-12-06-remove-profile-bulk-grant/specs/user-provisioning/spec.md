## MODIFIED Requirements

### Requirement: Select panel operations by installed release

Server and CLI panel operations SHALL resolve the installed panel version for each target. The registry SHALL accept stable releases starting at 3.1.0 and select the latest applicable strategy for each operation. An unsupported version SHALL return a compatibility error before dispatch.

#### Scenario: Select operations for a mixed panel fleet

- **WHEN** the registry resolves a 3.1.x panel and a panel running 3.2.0 or later
- **THEN** it selects individual request implementations for the former and synchronous bulk implementations for the latter
