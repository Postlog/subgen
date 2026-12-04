## Why

An expired rule provider makes a client wait for the origin, and restarting the server discards the last successful response. Clients should be able to read an existing local copy throughout an upstream outage.

## What Changes

- Persist verified downloads beside the database and share the directory with a separately scheduled process.
- Serve existing bytes immediately. Fetch on a request only for a missing file.
- Run a one-shot refresh from Docker cron every five minutes.

## Capabilities

### Modified Capabilities

- `rule-provider-mirror`: scheduled refresh, persistent fallback and first-download behavior.

## Impact

Affects the public rules handler, mirror service, CLI, Compose and manual deployment. Existing subscription URLs and database schema are preserved.
