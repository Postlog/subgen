# Design

Keep `subscription_configs.revision` (`vN`) and `draft_digest` strictly scoped to Mihomo Config editor saves so node or user mutations never bump unrelated users' editor revisions or create false positives.

Add a nullable `delivered_digest BLOB` column to `subscription_clients` (`migrations/0021-subscription-client-digest.sql`). On `GET /sub/mihomo/{token}`, stamp `fetched_at` before reading bindings and profile so a slower overlapping request cannot overwrite a newer delivery, render once with `render.Prepared.RenderWithDigest`, and persist the 32-byte SHA-256 digest alongside `(config_id, revision, personal)`.

`render.Prepared` parses `BaseYAML`, builds `rule-providers`, and hashes the static YAML section once per distinct config. Per-subscriber digest evaluation (`Prepared.DeliveryDigest`) hashes the precomputed static digest, the subscriber's generated `proxies`/`proxy-groups`/`rules`/`sub-rules` sections, and profile response headers (`Profile-Title`, `Content-Disposition` filename, `Profile-Update-Interval`) directly into SHA-256 without running `yaml.Marshal` per user. Both `RenderWithDigest` and `DeliveryDigest` share the exact section-building and hashing path, and `render.OptionsFromProfile` projects the same profile fields on delivery and admin checks.

A dedicated `internal/service/substatus` service evaluates freshness for `GET /admin/api/users` and `GET /admin/api/users/{id}/subscription-clients`:
- Users with zero observations or only pre-digest (`NULL`) rows skip inbound and profile reads completely.
- `ClientCounts` reads deliveries in one query, batches local bindings via `nodes.SubscriptionInboundsByUsers` (omitting 3x-ui panel API tokens), filters to locally complete subscribers via `fleet.BuildLocalSubscriber`, and loads only the distinct referenced configs once in `routing.SubscriptionProfiles` (with `mihomo_proxy_group_members` filtered by `config_id`).
- Pre-digest rows (`delivered_digest IS NULL`) and users with legacy panel-dependent bindings (`!complete`) fall back to `(config_id, revision)` without issuing panel network calls from admin reads.
- When a client's `(config_id, revision)` matches the current target but its `delivered_digest` differs, `userSubscriptionClients` sets `contentChanged: true` so Info labels it `(outdated · YAML changed)`.

Rule-provider file contents updated at unchanged URLs remain intentionally outside subscription digest tracking because Mihomo refreshes rule-providers independently by `interval` and subgen cannot attribute `/rules/` or upstream provider fetches to individual devices.
