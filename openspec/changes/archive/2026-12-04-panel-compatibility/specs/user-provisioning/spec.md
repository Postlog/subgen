## ADDED Requirements

### Requirement: Select panel operations by installed release

Server and CLI panel operations SHALL resolve the installed panel version for each target. Supported versions SHALL execute only strategies providing the requested result. An unsupported version SHALL return a compatibility error before dispatch.

#### Scenario: Mixed panel fleet

- **WHEN** a grant creates or attaches clients on a 3.1.x panel and a 3.2.x through 3.12.x panel
- **THEN** the former uses individual requests and the latter uses synchronous bulk requests

#### Scenario: Partial success

- **WHEN** the panel confirms some identities and another operation fails
- **THEN** the use case persists confirmed grants and a retried grant inspects the current bindings
