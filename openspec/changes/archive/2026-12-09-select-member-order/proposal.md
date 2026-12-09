# Proposal: Preserve Exact Member Order in Mixed `select` Proxy-Groups

## Why

Mihomo always evaluates and displays a proxy-group's static `proxies:` list before its `use:` proxy-providers (`adapter/outboundgroup/parser.go` prepends the `CompatibleProvider` of `proxies:` ahead of `use:` providers and rejects placing another group's `CompatibleProvider` inside `use:`). Previously, `PreservesMemberOrder()` only covered `fallback` and `relay`, leaving mixed `select` groups where an inbound precedes a static member (e.g. `[VLESS, Hysteria2, "No VPN" (DIRECT)]`) reversed in client UIs so the static option appeared first.

## What Changes

- Extend `ProxyGroupType.PreservesMemberOrder()` to `select` alongside `fallback` and `relay`, and add semantic predicates `SupportsDefaultSelected()` and `UsesNamedInboundWrappers()` on `ProxyGroupType`.
- Wrap each subscriber-available inbound in a mixed ordered `select` group (where an inbound precedes a static member) in a deduplicated `hidden: true` `select` wrapper named with the member's effective display name (member alias > config inbound alias > node inbound name) backed by the shared live `/proxies/inbounds/{id}` provider (`exclude-filter: ^__subgen_empty__$`, `empty-fallback: REJECT`). Static-first and pure-inbound `select` groups keep native `proxies:` + `use:` without wrappers.
- Emit the single leaf proxy inside `/proxies/inbounds/{id}` under the reserved internal name `__subgen_inbound_<id>__` (`mihomo.InboundProviderProxyName`) and reserve the entire `__subgen_` prefix in `IsReservedGroupName` / `IsReservedPolicyName` so a hidden wrapper's display name can never match its own `now` leaf proxy.
- Simplify `InboundProxyAlias` to `HasInboundProxyProvider` (expanding SQL authorization to `select`, `fallback`, and `relay` and removing the unused `mihomo_inbound_aliases` join and `RenderInboundProxy` alias argument).
- Include effective display names of `UsesNamedInboundWrappers()` group members in `subscriptionDraftDigest` so alias changes bump the subscription revision, drop the unreachable `autoFirstInbound` workaround, and update MCP hints and tests.

## Capabilities

- `mihomo-rendering`: Exact operator member ordering for mixed `select` groups via named hidden wrappers backed by shared `/proxies/inbounds/{id}` providers, and `__subgen_*` prefix reservation.
- `subscription-delivery`: Live `/proxies/inbounds/{id}` authorization for mixed ordered `select`/`fallback`/`relay` groups and `__subgen_inbound_<id>__` leaf proxy naming.
