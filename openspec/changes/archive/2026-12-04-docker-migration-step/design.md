## Context

The HTTP server and a scheduled process share a SQLite file. The existing runner already orders migrations and tracks their completion. Running that logic from a connection constructor makes schema ownership implicit and permits concurrent migration attempts.

## Decision

Package `cmd/migrate` in a one-shot container. It prepares the database directory, opens the standard repository connection and calls the existing runner. Compose starts the API and cron after `migrate` exits successfully. Production deploys stop the previous API and scheduler before starting this sequence. Both runtime processes and subctl use the ordinary repository connection.

## Alternatives

Running migrations from either long-lived process couples schema changes to its lifecycle. Running them exclusively from a CI script would leave local Compose startup with different behavior.

## Consequences

The database volume and path must be shared by all three services. Failed migrations block startup until the cause is fixed and Compose is retried. Direct Go runs and test databases run the migration step explicitly.
