## ADDED Requirements

### Requirement: Indexed subscription token resolution

An existing link SHALL resolve to its owner by an indexed digest without scanning unrelated users. Previously issued links SHALL survive a database upgrade under the same secret.

#### Scenario: Delete or rotate credentials

- **WHEN** the user is deleted or the server starts with a new secret
- **THEN** the old token returns 404
