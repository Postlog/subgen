## ADDED Requirements

### Requirement: Indexed subscription token resolution

An existing link SHALL resolve to its owner by an indexed digest without scanning unrelated users. New users SHALL receive a digest in the creation transaction. Previously issued links SHALL resolve after a manual digest backfill under the same secret.

#### Scenario: An existing user is awaiting manual backfill

- **WHEN** a request supplies a valid token for a user whose digest is NULL
- **THEN** the service returns 404

#### Scenario: Delete or rotate credentials

- **WHEN** the user is deleted or the server starts with a new secret
- **THEN** the old token returns 404
