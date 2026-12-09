# Proposal: Remove Live-Breaking Group Inbound Wrappers and Enforce Ordered Group Validation

## Why

Wrapping inbound members of mixed ordered proxy-groups (`select`, `fallback`, `relay`) in hidden `select` groups backed by `/proxies/inbounds/{id}` (introduced in #163/#164 and extended to `select` in #182) had two severe regressions:

1. **Broke live proxy-provider delivery:** Once a group switched from `use: [group-<name>]` to `proxies: [<wrapper>, ...]`, adding/removing inbounds, reordering members, or renaming aliases in `select` groups froze into the main subscription YAML and stopped updating live without a profile reload.
2. **Broke Mihomo client UIs (such as ClashMi):** ClashMi's `getNowChain` traverses `node.now` recursively without skipping `hidden: true` groups and renders the bottom two chain entries (`data[1] -> data[0]`). Combined with the `__subgen_inbound_<id>__` leaf name needed to avoid infinite recursion when `wrapper.name == leaf.name`, the home screen displayed `<Proxy> -> __subgen_inbound_<id>__` (or `_inbound_<id> -> __subgen_inbound_<id>__`), while `ProxyBoardScreen` showed `Selector` instead of the real protocol (`Hysteria2`/`VLESS`) and disabled per-node delay tests (`canDelayTest("Selector") == false`).

## What Changes

- Remove all per-inbound wrapper synthesis from proxy-groups (`needsOrderedInboundWrappers`, `buildOrderedGroupMembers`, `ensureNamed`, `UsesNamedInboundWrappers`) and remove the synthetic `__subgen_inbound_<id>__` leaf proxy name (`InboundProviderProxyName`).
- Add `PolicyKind.CanLiveInProxyProvider()` (`PolicyInbound`, `PolicyDirect`, `PolicyReject`) and `ProxyGroup.SplitMembers()` / `GroupDraft.SplitMembers()` as the single source of truth for partitioning members between static `proxies:` and live `use: [group-<name>]`:
  - In ordered groups (`select`, `fallback`, `relay`) containing inbounds, `DIRECT` and `REJECT` (with optional aliases) after the last static-only member are emitted natively as `{type: direct, udp: true}` / `{type: reject}` inside `/proxies/groups/{name}`, keeping mixed `[inbound..., DIRECT/REJECT]` groups 100% live, wrapper-free, and in exact operator order.
- Enforce strict save-time and live edit-time validation (`mihomo.ErrGroupInboundBeforeStatic`): in ordered groups (`select`, `fallback`, `relay`), placing an `inbound` before a static-only member (`group`, `PASS`, `REJECT-DROP`, `REJECT-NO-DROP`) is rejected because Mihomo always places `proxies:` before `use:` and forbids placing groups in `use:`.
- Expose `preservesOrder` on `proxyGroup.types[]` and `canLiveInProvider` on `actions[]` in both `GET /admin/api/config/mihomo/schema` and MCP `subgen_get_mihomo_schema`, and surface live inline validation errors in the admin SPA (`app.js`).
- Scope `/proxies/inbounds/{id}` (`InboundProxyAlias`) exclusively to direct top-level `PolicyInbound` routing rules and restore human display names/aliases in `RenderInboundProxy`.

## Capabilities

- `mihomo-config`: Save/validate rejection (`ErrGroupInboundBeforeStatic`) and schema-driven edit-time validation for ordered groups placing inbounds before static-only members.
- `mihomo-rendering`: Zero hidden inbound wrappers on proxy-groups; native `DIRECT`/`REJECT` entries inside ordered `group-<name>` providers; direct-rule-only `_inbound_<id>` wrappers.
- `subscription-delivery`: `/proxies/groups/{name}` serves trailing `DIRECT`/`REJECT` alongside inbounds for ordered groups; `/proxies/inbounds/{id}` serves only direct-rule inbounds with their human display alias.
