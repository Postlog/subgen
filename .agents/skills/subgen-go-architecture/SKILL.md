---
name: subgen-go-architecture
description: >-
  Use when designing, writing, or refactoring Go code in subgen across internal/entity,
  internal/clients, internal/repository, internal/service, internal/usecase, or
  internal/mihomo (layering, contract.go mocks, sentinel errors, uniqueness handling,
  mihomo routing schema, and ConfigKind ownership).
---

# subgen Go Architecture Rules

Apply these rules to all new Go code in `subgen`; when touching older code, bring it up to these standards in the same change.

## Layers & composition

- **Top-down dependencies:** `handlers | mcp/tools -> usecase/service -> repository | clients`. Lower layers never import or know about upper layers.
- **Composition root:** `cmd/service/main.go` opens SQLite (`repository.Open()` returns `*sql.DB`), constructs per-entity repositories, clients, services, handlers, and the ogen server. There is no `App` oracle or `repository.Store` bundle.
- **One package per entity/action:** Per-entity repositories in `internal/repository/<entity>/` (one method per `.go` file); per-action handlers in `internal/handlers/<action>/`.
- **Narrow caching:** Caches live inside a specific repository wrapper or service (e.g. `internal/service/fleet` owns the fleet TTL cache; `internal/service/ruleset` owns the provider mirror), never as global atomic snapshots.
- **Static config only:** `internal/config` exposes `Load() (Config, error)` with validation and at most simple getters. Pass concrete primitive fields into constructors — never pass `*config.Config` past `main`. No DB-loaded config (`FromStore`) and no default seed data in code.

## External-API clients (`internal/clients/<dep>/`)

- **Thin adapters, zero business logic:** Hold only connection mechanics (`http.Client`, timeouts). Node names, public hosts, and per-node tokens are **not** client state — pass credentials/target per method call (one client instance per process).
- **No fat methods:** Never pull a list (`ListInbounds`) inside a client method to search/filter for a specific use case; return raw domain data and put selection logic in the service layer.
- **DTO -> domain boundary:** Keep private wire DTOs with JSON tags matching the upstream API quirks and map them to `internal/entity` types on return. External callers see only `entity.*`.
- **File layout & tests:** One method per `.go` file (`list_inbounds.go`, `add_client.go`, `del_client.go`) with a matching unit test mocking HTTP (`httptest.Server` or `http.RoundTripper`, no live network).

## `internal/entity` — self-documenting types

- Shared domain kernel structs (`Node`, `Inbound`, `User`, `Proxy`, `Subscriber`, `Panel*`, `Fleet`, `Connection`) with **no I/O or network calls**.
- Express traits with typed constants/enums or booleans — never magic strings and never substring inspection (`strings.Contains`, `strings.HasPrefix`). Any rare exception requires a justifying comment.
- Prefer strong types (e.g. `github.com/google/uuid.UUID` for client IDs); document built-in exceptions in a comment (e.g. `Node.PanelBaseURL` stays `string` because it passes directly through SQLite/forms and path concatenation).
- Reference entities by numeric ID across boundaries and diff/search keys (`node.id`, `node_inbounds.id`). Names are display-only (except inbound names as fleet-wide unique proxy labels, and `inbound_port` for matching external 3x-ui inbounds).

## Dependencies: `contract.go` + mockgen

Every service, usecase, or handler declares its dependencies as **private interfaces in its own `contract.go`** (interface segregation) with a `mockgen` directive:

```go
//go:generate go tool mockgen -source=contract.go -destination contract_mocks.go -package $GOPACKAGE
package users

import (
	"context"

	"github.com/postlog/subgen/internal/entity"
)

type usersRepo interface {
	ByID(ctx context.Context, id int64) (*entity.User, error)
}

type fleetService interface {
	Invalidate()
}
```

- **Naming rule:** Name interfaces after the concrete dependency kind: `<entity>Repo` (`usersRepo`, `nodesRepo`, `configsRepo`, `routingRepo`), `<entity>Service` (`fleetService`, `panelService`, `sublinksService`), or `<entity>Client` (`panelClient`). Abstract role names (`subLinker`, `configResolver`, `mihomoReader`, `creator`, `deleter`) are **forbidden**.
- Run `go generate ./...` (`make generate`) to update `contract_mocks.go`.
- In unit tests, use only the package's own `Mock*` types from its `contract.go` — never import another package's mocks.
- Test only exported methods; private helpers are covered through exported callers.

## Errors, uniqueness, and logging

- **Sentinel domain errors** live in `internal/entity` (or `internal/mihomo`). Return them directly (`return entity.ErrNameTaken`) without interpolating IDs/names into the error text.
- **Technical wrapping in lower layers:** Wrap dependency calls with `fmt.Errorf("<field>.<Method>: %w", err)`. Do not re-wrap errors returned by private methods in the same package. Never put human-readable user messages in `repository`, `service`, or `clients`.
- **Logging belongs to handlers only:** Lower layers do not log — they return wrapped errors.
- **Uniqueness from SQLite constraint codes (no pre-check SELECTs):** Catch duplicates via `internal/repository/dberr.IsUniqueViolation` (`errors.As` -> `*sqlite.Error.Code()` in `{2067 SQLITE_CONSTRAINT_UNIQUE, 1555 SQLITE_CONSTRAINT_PRIMARYKEY}`, no string matching) and translate to domain sentinels (`entity.ErrNameTaken`, `ErrNodeNameTaken`, `ErrInboundDuplicate`, `ErrRuleProviderNameTaken`).

## `internal/mihomo` subdomain & `ConfigKind` ownership

- `internal/mihomo` is an intentional cohesive subdomain (schema types `RoutingRule`/`ProxyGroup`/`PolicyRef`/`RuleProvider`, catalogs, `DecodeConfig`/`ValidateDraft`, and `render/`).
- **Hard import rules:** `internal/mihomo` MUST NOT import `internal/entity` or `net/http`; inbound/group references use `int64` IDs. Only `internal/mihomo/render/` may import both `internal/entity` and `internal/mihomo`.
- **Structured routing, zero magic strings:** `PolicyRef{Kind, InboundID, GroupID}` is shared by rule targets and group members; `internal/mihomo/render/policy.go` resolves per-subscriber proxy names (unavailable inbounds are dropped; empty groups fall back to `DIRECT`). At the HTTP save boundary, group references use array indices so DB IDs do not leak.
- **Single-source catalogs:** `RuleTypeCatalog`, `ProxyGroupTypeCatalog`, `BuiltinPolicyKinds`, `RuleProviderBehaviors`, `RuleProviderFormats`, `GeneratedKeys`, and `PolicyCategories` live in `internal/mihomo` and drive both `/admin/api/config/mihomo/schema` and MCP `subgen_get_mihomo_schema`.
- **Engine-agnostic ownership:** `subscription_configs(id, user_id, kind, created_at)` anchors a base config (`user_id NULL`) plus at most one custom snapshot per `(user_id, kind)` where `kind` is typed `entity.ConfigKind`. `internal/repository/configs` knows nothing about mihomo and clones via a narrow `cloner` contract (`routing.CloneConfig` in a shared tx).
- **Subscription dispatch (`/sub/{kind}/{token}`):** Validates `kind` against `map[entity.ConfigKind]sub.EngineRenderer` wired in `cmd/service`; `sub.MihomoRenderer` encapsulates all mihomo reads so the handler stays engine-generic.
