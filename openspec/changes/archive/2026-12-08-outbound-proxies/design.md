# Design

## Context

Some 3x-ui panels and upstream rule-provider mirrors cannot be reached reliably over direct connections from the host running subgen (for example due to transit filtering between nodes). Relying solely on process-wide `HTTPS_PROXY`/`NO_PROXY` environment variables requires container redeploys on every change and cannot route different panels or mirrors through different tunnels or distribute requests across redundant proxies.

## Considered Options

1. **Process environment variables only (`HTTPS_PROXY` + `NO_PROXY`)** — simple, but requires restarts/redeploys and allows only one global proxy.
2. **Per-node `panel_proxy_url` column** — dynamic per panel, but duplicates proxy URLs when shared across panels and does not cover mirrored rule providers or multi-proxy failover.
3. **First-class `outbound_proxies` registry in SQLite with M:N target bindings (chosen)** — named proxies managed from a dedicated `Proxy` modal in the admin header and mirrored into the node create/edit modal, targeting both `nodes` and mirrored external `mihomo_rule_providers`.

## Decision

Add migration `0024-outbound-proxies.sql` introducing `outbound_proxies`, `outbound_proxy_nodes`, and `outbound_proxy_rule_providers`. Node bindings use a cascading FK to `nodes(id)`. Mirrored rule-provider bindings use `(config_id, provider_name)` with a cascading FK to `subscription_configs(id)` rather than `mihomo_rule_providers.id`, because `SaveMihomoConfig` replaces provider rows with fresh IDs on every save.

Add `internal/netproxy` with a shared `http.Transport.Proxy` callback (`ProxyFunc`) that reads a per-request proxy URL from `req.Context()` and falls back to `http.ProxyFromEnvironment(req)` when unset. Both `clients/xui` and `ruleset` (`Checker` and `Mirror`, including `cmd/crons/refresh-rules`) share this transport mechanism: `net/http.Transport` natively keys connection pools by `(proxyURL, target)` so a single transport safely serves dynamic proxy changes without leaking pools. When multiple enabled proxies match a target, `netproxy.PickRandom` picks one uniformly at random per HTTP request.

## Consequences

- Operators can add, edit, toggle, or delete outbound proxies live in the UI; both the API server and the 5-minute `refresh-rules` cron pick up changes on the next request without restarts.
- New nodes whose 3x-ui panels are unreachable directly can select existing proxies right inside the New Node modal so initial compatibility checks and VLESS import succeed.
- Authored rule providers (which never perform upstream HTTP requests) and non-mirrored external providers are excluded from proxy target selection.
