## ADDED Requirements

### Requirement: Select panel operations by installed release

Server and CLI panel operations SHALL resolve the installed panel version for each target. The registry SHALL accept stable releases starting at 3.1.0 and select the latest applicable strategy for each operation. An unsupported version SHALL return a compatibility error before dispatch.

#### Scenario: Mixed panel fleet

- **WHEN** a grant creates or attaches clients on a 3.1.x panel and a panel running 3.2.0 or later
- **THEN** the former uses individual requests and the latter uses synchronous bulk requests

#### Scenario: Partial success

- **WHEN** the panel confirms some identities and another operation fails
- **THEN** the use case persists confirmed grants and a retried grant inspects the current bindings
