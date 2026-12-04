## Why

Opening a repository currently applies pending schema changes. The deployment needs to finish migration once before the API and scheduled jobs can use the database.

## What Changes

- Run the existing migration runner in a one-shot Docker service.
- Make the API, CLI and job use the same SQLite connection setup.
- Gate startup of both long-lived Compose services on successful migration.

## Capabilities

### Modified Capabilities

- `database-migrations`: explicit deployment step and failure handling.

## Impact

Affects local and production Compose, image delivery, direct Go entry points and test bootstrap. The migration history and SQL files stay compatible with existing databases.
