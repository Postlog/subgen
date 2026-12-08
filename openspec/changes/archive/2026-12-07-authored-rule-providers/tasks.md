# Tasks

- [x] Add `mihomo_rule_providers.source` and `mihomo_authored_matchers` migration (`0021`) and repository read/save/clone persistence.
- [x] Extend `internal/mihomo` decoding, validation, and classical-text rendering with SHA-256 local provider paths.
- [x] Expose `GET /sub/{kind}/{token}/rules/{name}` via OpenAPI/ogen without fleet lookups, and add visual + bulk-line editing and block clipboard support in the admin SPA.
- [x] Cover unit, SQLite integration, and black-box `apitest` live-update scenarios.
