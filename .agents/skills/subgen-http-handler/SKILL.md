---
name: subgen-http-handler
description: >-
  Use when adding or modifying HTTP endpoints, OpenAPI specs (openapi/), ogen handlers
  (internal/handlers/*), error responses, handler slog logging, or black-box API tests
  (apitest/) in subgen.
---

# subgen HTTP Handlers, OpenAPI/ogen, and API Tests

## OpenAPI + ogen workflow

1. Edit or add the operation spec in `openapi/<endpoint>.yaml` and wire its `$ref` in `openapi/openapi.yaml`.
2. Regenerate the server and types: `go generate ./internal/oas/`.
3. Implement the operation in its own package `internal/handlers/<action>/handler.go` (with private interfaces in `contract.go` + `go generate ./...`).
4. Forward the method in `internal/handlers/api/server.go` (no `UnimplementedHandler` — the compiler enforces completeness) and wire dependencies in `cmd/service/main.go`.
5. **Check MCP parity:** If the change is operator-facing, follow `.agents/skills/subgen-mcp-parity/SKILL.md` in the same PR.

## Routing & auth rules

- **Never register HTTP routes by hand.** The generated `ogen` server is mounted at `/` on stdlib `http.ServeMux`; the only non-ogen route is `/admin/static/*` (static file server).
- Browser pages (`GET /admin/login`, `GET /admin`, `GET /admin/{view}`) are also `ogen` operations returning raw HTML or `302`; their session cookie is an `ogen` cookie parameter validated via `web.Session.Valid` so pages redirect instead of returning `401`.
- `/admin/api/*` endpoints are gated by the shared `ogen` `SecurityHandler` (cookie `subgen_admin` -> `401`). Admin auth is always enabled (`SUBGEN_ADMIN_PASSWORD` is mandatory). Login is `POST /admin/api/login` (`200` + `Set-Cookie`); logout is `POST /admin/api/logout` (`204`).

## Response contracts & validation

- **Idiomatic responses:** Read endpoints return typed JSON; mutations return `2xx {message}` (`MessageResponse`) or `4xx {errMessage}` (`ErrorResponse`) from `openapi/common.yaml`. No `{ok, msg|err}` envelopes and no redirects on JSON paths.
- **Shape in OpenAPI, value validation in services:** Put only structural shape (`required`, `type`, `format`) in OpenAPI. Do **not** add value constraints (`minLength`, `minItems`, `minimum`, `maxLength`, `pattern`) in OpenAPI — ogen turns them into a vague `400 "Bad request"`.
- Validate values in the service layer (`internal/service/nodes`, `internal/mihomo`, etc.) returning sentinel errors (`entity.ErrValidation*`, `mihomo.Err*`). Do not validate surrogate PK IDs (`id >= 1`) — missing IDs naturally return not-found.

## Error classification & `slog` logging

- Classify errors explicitly in each handler via `errors.Is` / `switch` on expected sentinels:
  - Known domain sentinel -> typed `4xx` response with a **local English text constant** defined in that handler + `slog.Warn`.
  - Everything else (DB, panel, marshal, unexpected infra failure) -> `slog.Error` with context + `return nil, err` (becomes `5xx`). **Never return a DB error as 400.**
- Do not introduce a shared global `UserMessage(err)` mapper across handlers; keep message constants local to each handler.
- **Structured `slog` format:** Message MUST follow `"handler <name>: <event>"` with dynamic values passed only as structured fields:
  ```go
  slog.Warn("handler node_delete: delete failed", "id", id, "err", err)
  ```
- The central `ErrorHandler` in `internal/handlers/api` logs only errors that never reached a handler (security/request-decode failures); it must not double-log handler 5xx errors.

## Black-box API tests (`apitest/`)

- Suites live in `apitest/` (`auth`, `config`, `mcp`, `nodes`, `sub`, `users`) under the `apitest` build tag, running against real 3x-ui containers via `make apitest` (or `make -C apitest test`). See `apitest/README.md`.
- **Do NOT build request bodies from generated `internal/oas` structs.** Use `map[string]any`, hand-rolled structs, or raw JSON so tests verify the real wire contract (field names, tags, status codes, error messages).
- Send explicit empty slices (`[]`) for required array fields (`groups`, `rules`, `providers`, `inbounds`, etc.) — `null` (JSON-encoded `nil` slice) is strictly rejected by the server.
