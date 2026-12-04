## Context

The public API and refresh job run in separate containers on the same host and share the database directory. A one-shot deployment step owns migrations. The scheduler needs read access to the catalog and write access to the mirror directory.

## Decision

Supercronic runs commands from the root `crontab` in a separate Compose service. Each job has its own Go entry point under `cmd/crons/`. The five-minute schedule sets the resolution of the provider TTL. Read the enabled catalog once per run and fetch each distinct URL and format using the shortest applicable TTL. Limit the number of simultaneous downloads. A failing source does not prevent other sources from refreshing.

Use a file per source and format. The handler opens an existing file without checking its age. Writers acquire an advisory file lock, recheck freshness or existence and stream the HTTP body to a staging file, validate its declared format and publish by renaming it on the same filesystem. An open reader can finish with the old version. A short cold-failure backoff avoids repeated origin requests during a burst.

## Alternatives

An in-process timer ties refresh scheduling to the API lifecycle. A host crontab requires managing software and schedules outside Compose. A database blob would make a potentially large publication compete with normal application writes.

## Consequences

The shared filesystem must support advisory locks and atomic rename. Restarting either process preserves the last good bytes. Disabling a mapping removes access on the next request. Unreferenced files remain on disk. A stopped cron leaves the last successful version available until refresh resumes.
