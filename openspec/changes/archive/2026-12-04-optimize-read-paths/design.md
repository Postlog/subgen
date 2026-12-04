## Context

The admin directory, panel traffic, HMAC authentication and mirror bytes have different owners and freshness requirements.

## Decision

- Read the requested directory page from SQLite whenever Users opens, filters change, or the document becomes visible again. This picks up profile grants and changes made in other admin sessions. Fetch profile titles for this page in one query per engine, including a personal profile with an empty title. The server keeps traffic and client presence separately from the directory.
- Coalesce concurrent live polls. All callers share a complete observation for 15 seconds or a partial observation for three seconds. Readers trigger refresh on expiry. These initial windows trade polling cost against the delay in observing direct panel changes and recovery. Keep one bounded poll running if a reader leaves. Invalidate explicitly after successful node changes, individual panel writes and grant pages that write or recover bindings. A failed panel request can have partial effects. An invalidated poll cannot publish over its replacement. Accept genuine traffic resets and preserve the last complete subscription counters during an outage.
- Store SHA-256 of the existing subscription token in a unique SQLite index. The token is an irreversible HMAC of the subscription ID. An index on the ID alone cannot resolve it. Compute the digest in the creation transaction. On upgrade or secret rotation the operator populates existing users' digests manually. Recheck the HMAC of the row under the active secret. Deletion removes the indexed row.
- A one-row SQLite revision follows committed mirrored-provider changes, including cascades and edits through another connection. An ordinary GET checks the revision by its primary key. Build the scoped and legacy mappings only on change. The API opens the published file by source URL and format. The cron command checks active sources for refresh; files persist independently of catalog reloads. A request that overlaps a save can observe either version. A request started after the commit observes the change.

## Alternatives and trade-offs

Caching complete user pages in the browser would require invalidation across search, pagination, profile title edits, grants and admin sessions. A short TTL for the mirror catalog could continue to serve a disabled private mirror. Changing the subscription URL format would require clients to reinstall profiles. Existing subscription URLs resume working after the manual backfill with the same secret. Mirror requests pay for one small SQLite revision read. Panel changes made outside subgen become visible on the first read after the observation expires and the panel responds.
