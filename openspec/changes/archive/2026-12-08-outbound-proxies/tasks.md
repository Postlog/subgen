# Tasks

- [x] Add `migrations/0027-outbound-proxies.sql` (`outbound_proxies`, `outbound_proxy_nodes`, `outbound_proxy_rule_providers`).
- [x] Implement `internal/netproxy` (`ProxyFunc`, `WithProxyURL`, `PickRandom`, `ValidateURL`, `RedactURL`) with unit tests.
- [x] Implement `internal/entity/proxy.go`, `internal/repository/proxies` (with SQLite integration tests), and `internal/service/proxies` (with unit tests).
- [x] Wire per-request proxy selection into `internal/clients/xui`, `internal/service/xuipanel`, `internal/service/nodes`, `internal/service/fleet`, `internal/usecase/users`, `internal/service/ruleset` (`Checker` and `Mirror`), and `cmd/crons/refresh-rules`.
- [x] Expose `/admin/api/proxies`, `/admin/api/proxies/save`, `/admin/api/proxies/delete` plus `proxyIds` on node endpoints and optional mirror lookup on provider check via OpenAPI/ogen and handlers.
- [x] Add the `Proxy` navbar button and management modal (with collision badges and enabled toggle) plus synchronized proxy selection in the node modal.
