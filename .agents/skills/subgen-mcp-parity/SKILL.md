---
name: subgen-mcp-parity
description: >-
  Use whenever adding, modifying, or removing operator-facing functionality in the HTTP
  Admin API, openapi/, internal/entity, internal/mihomo, services/usecases, or
  internal/mcp/* to maintain API-to-MCP parity, scopes, LLM-first schemas, and ToolError
  contracts.
---

# subgen MCP Server Parity & Contract Rules

The built-in Streamable HTTP MCP server (`internal/mcp/`, mounted at `/mcp` when `SUBGEN_MCP_ENABLED=true`) is a **first-class operator interface** alongside `/admin/api/*`, not a sidecar allowed to drift behind the HTTP API.

## API-to-MCP parity (same PR)

Whenever a PR adds, changes, or removes operator-facing behavior in `/admin/api/*`, `openapi/`, `internal/entity`, `internal/mihomo` (catalogs, validation, rendering), or services/usecases, evaluate and update MCP **in the same PR**:

- Reflect new or changed fields, filters, validation sentinels, and schema catalog entries (e.g., inbound options, authored rule-providers, subscription freshness fields like `content_changed`) in:
  - `internal/mcp/tools/<area>/` DTOs and handlers
  - `subgen_get_mihomo_schema` (when `internal/mihomo` catalogs change)
  - error classifiers (`internal/service/mihomocfg`, `mapNodeError`, `mapUserError`, etc.)
  - unit tests and `apitest/mcp/`
- For new operator actions or resources: either extend an existing `subgen_*` tool or add a new typed, scoped tool, and update:
  - `serverInstructions` in `internal/mcp/server/server.go`
  - `openspec/specs/mcp/spec.md`
  - `docs/subgen.md`
- **Explicit exclusions (do NOT mirror in MCP):**
  - Browser-only UI/session mechanics (HTML shells, login cookies, SPA routes, CSS).
  - Server-side secrets (such as 3x-ui API Bearer tokens, which remain strictly write-only across Admin API, UI, and MCP). Client-facing values rendered into subscriber YAML (e.g., Hysteria2 passwords) are not server secrets and stay consistently visible across all surfaces.

## Thin adapters over shared services

- Follow the same top-down layer rule as HTTP handlers: `internal/mcp/tools/* -> usecase/service -> repository/clients`.
- Never duplicate validation, provisioning, freshness calculation, or rendering logic inside MCP tool packages — reuse or extract shared services (`service/nodes`, `service/mihomocfg`, `service/substatus`, `usecase/users`, `service/fleet`, `service/ruleset`).

## Naming, scopes, and LLM-first schemas

- **Tool names:** `snake_case` with the `subgen_` prefix (avoids collisions with `3x-ui` MCP servers in the same client). Raw HTTP escape hatches (`call_endpoint`, `get_openapi_spec`, etc.) are forbidden.
- **Registration:** Always register tools via `mcpserver.AddScopedTool` with:
  - Explicit minimum scope (`mcp:read`, `mcp:write`, or `mcp:admin`).
  - Complete `mcp.ToolAnnotations`: `Title`, `ReadOnlyHint`, **explicit `DestructiveHint`** (MCP treats omitted `destructiveHint` as `true`), `IdempotentHint`, `OpenWorldHint`.
  - `mcpserver.InputSchemaFor[In](...)` — strips `"null"` from required arrays and wires `enum` directly from domain catalogs in `internal/mihomo` / `internal/entity`.
- **Duplicate constraints in `jsonschema:"..."` descriptions:** Some MCP clients strip JSON Schema `enum` and `minimum`/`maximum` keywords when forwarding tools to LLMs. Always repeat allowed values, numeric bounds, defaults, and full-array replacement warnings in the field's `description`.
- **Structured errors:** Return `mcpserver.ToolError` codes with actionable recovery hints (e.g., which discovery tool to call on `not_found`, or `current_revision` on `revision_mismatch`). Never leak raw DB/driver errors or stack traces.
