## Tasks

- [x] Add `PolicyKind.CanLiveInProxyProvider()`, `ProxyGroupTypeOptions.PreservesOrder`, `ProxyGroup.SplitMembers()` / `GroupDraft.SplitMembers()`, and `ErrGroupInboundBeforeStatic` in `internal/mihomo`, removing `UsesNamedInboundWrappers()` and `InboundProviderProxyName()`
- [x] Reject ordered groups with an inbound before a static-only member in `GroupDraft.Valid()` and add unit tests in `internal/mihomo/validate_test.go`
- [x] Remove `needsOrderedInboundWrappers`, `buildOrderedGroupMembers`, and `ensureNamed` from `internal/mihomo/render/`, emit provider-native `DIRECT`/`REJECT` in `RenderGroupProxies`, restore human aliases in `RenderInboundProxy`, and update render unit tests
- [x] Update `GroupForProxies`, replace `HasInboundProxyProvider` with `InboundProxyAlias`, simplify `subscriptionDraftDigest` using `SplitMembers()`, and update routing integration tests
- [x] Expose `preservesOrder` and `canLiveInProvider` in `openapi/config_schema.yaml`, `config_schema`, and MCP `subgen_get_mihomo_schema`; map `ErrGroupInboundBeforeStatic` in `config_save` and `service/mihomocfg`; regenerate ogen/mocks
- [x] Add schema-driven live edit-time validation for ordered group member placement in `internal/handlers/web/static/app.js`
- [x] Update `apitest/sub/`, OpenSpec main specs, `docs/subgen.md`, and `CHANGELOG.md`
- [x] Run full verification suite (`make generate`, `make test`, `make integration`, `make lint`, `make apitest`, `openspec validate --specs --strict`)
