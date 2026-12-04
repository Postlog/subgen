## Implementation and verification

- [x] Coalesce panel reads and fence publication across invalidation and cancellation.
- [x] Reload directory assignments on navigation and batch page title reads.
- [x] Index subscription token digests on creation and cover missing or stale digests on lookup.
- [x] Track mirror catalog revisions with transactional SQLite triggers.
- [x] Exercise concurrency, rollback, scoped and legacy URLs, and indexed lookups at 10,000 users.
