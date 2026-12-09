# Tasks: Preserve Exact Member Order in Mixed `select` Proxy-Groups

- [x] Extend `PreservesMemberOrder()` to `GroupSelect` and add `SupportsDefaultSelected()` / `UsesNamedInboundWrappers()` predicates on `mihomo.ProxyGroupType`
- [x] Add `InternalProxyNamePrefix` (`__subgen_`) and `InboundProviderProxyName(inboundID)` in `internal/mihomo/routing.go` and reserve the prefix in `IsReservedGroupName` / `IsReservedPolicyName`
- [x] Refactor `inboundWrapperPool` to share one `inbound-<id>` provider across anonymous (`ensure`) and named (`ensureNamed`) hidden wrappers, and emit `__subgen_inbound_<id>__` in `RenderInboundProxy`
- [x] Render mixed ordered `select` groups into `proxies:` via named hidden wrappers in `buildOrderedGroupMembers`, reserve resolved inbound display names in `buildSections`, and remove the unreachable `autoFirstInbound` workaround
- [x] Simplify `InboundProxyAlias` to `HasInboundProxyProvider` (authorizing `select`, `fallback`, `relay`), update `subscriptionDraftDigest` for `UsesNamedInboundWrappers()` display names, and sync HTTP/MCP callers and mocks
- [x] Update unit, integration, and black-box API tests, OpenSpec specs, and `CHANGELOG.md`; verify `make integration`, `make lint`, `make apitest`, and `openspec validate --specs --strict`
