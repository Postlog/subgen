---
name: subgen-db-migration
description: >-
  Use when adding or modifying SQLite schema migrations in migrations/, running
  cmd/migrate, or rebuilding tables with foreign keys in subgen.
---

# subgen SQLite Migrations

## Ordered runner & file naming

- `migrations.Apply(ctx, db)` (`migrations/embed.go`, `migrations/run.go`) is executed by `cmd/migrate` as a one-shot step before the API server and scheduled cron jobs start.
- `migrations/0001-init.sql` is an **immutable baseline** (`CREATE ... IF NOT EXISTS`). Never edit `0001-init.sql` or any already-merged migration file.
- Add every structural change as a new file `migrations/NNNN-<slug>.sql` using the next sequential number (check `origin/main` first so parallel PRs do not collide). Lexical filename sort defines apply order.
- Migrations are **forward-only** (no down migrations) and recorded once in `schema_migrations`. A failure aborts startup (`log.Fatal`) without recording the failed migration, so it retries cleanly.

## Pure DDL & connection PRAGMAs

- Standard `NNNN-*.sql` files run inside a single transaction alongside their `schema_migrations` insert.
- Connection-level PRAGMAs (`journal_mode=WAL`, `foreign_keys`, `busy_timeout`) belong in the SQLite DSN (`internal/repository/open.go`), not in migration files (`PRAGMA journal_mode` cannot run inside a transaction).
- Never write in-code Go migrations or `*.manual.sql` scripts.

## Table rebuilds (`.notx.sql` escape hatch)

When SQLite requires toggling `PRAGMA foreign_keys = OFF` (which is a no-op inside a transaction) to rebuild or drop a referenced table:

1. Name the file `migrations/NNNN-<slug>.notx.sql`.
2. `applyNoTx` executes it on a dedicated connection outside an outer transaction and discards the connection afterward so PRAGMA state never leaks into the pool.
3. Because there is no outer runner transaction, a `.notx.sql` file **must manage its own `BEGIN`/`COMMIT` transaction AND insert its own row into `schema_migrations`** inside that transaction (see existing `migrations/0003-strict-mihomo-refs.notx.sql`, `0004-mihomo-rule-children.notx.sql`, `0020-drop-inbound-port-unique.notx.sql`).
4. When renaming tables during a rebuild, verify FK integrity (`PRAGMA foreign_key_check`) before committing and set `PRAGMA legacy_alter_table=ON` if needed so SQLite does not rewrite foreign keys in other tables into dangling references.

## Verification

Run repository integration tests against a fresh SQLite DB:

```sh
make integration
```
