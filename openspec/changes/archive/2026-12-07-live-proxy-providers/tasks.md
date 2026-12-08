# Tasks: Live Proxy-Providers

- [x] Add `migrations/0024-proxies-interval.sql` and wire `ProxiesInterval` through `internal/mihomo`, `internal/repository/routing`, OpenAPI, `config_get`, `config_save`, `cmd/subctl`, and the admin SPA.
- [x] Add `"proxy-providers"` to `mihomo.GeneratedKeys()`.
- [x] Implement `internal/mihomo/render/proxy_providers.go` and update `groups.go`, `rules.go`, and `render.go` to emit server-filtered `proxy-providers`, hidden `_inbound_<id>` wrapper groups, provider `health-check:` blocks, and the `direct` cache-eviction fallback.
- [x] Add OpenAPI definitions and handlers for `/sub/{kind}/{token}/proxies`, `/sub/{kind}/{token}/proxies/groups/{name}`, and `/sub/{kind}/{token}/proxies/inbounds/{id}`.
- [x] Update unit, integration, and black-box API tests (including `apitest/sub/live_proxies_test.go`).
- [x] Update OpenSpec specs and `CHANGELOG.md`.
