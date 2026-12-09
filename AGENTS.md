# AGENTS.md — subgen

`subgen` is a standalone Go + Vue 3 SPA subscription server for mihomo (Clash.Meta). It provisions VLESS/Hysteria2 clients across a fleet of [`MHSanaei/3x-ui`](https://github.com/MHSanaei/3x-ui) panels, renders per-subscriber mihomo configs, and exposes an optional built-in MCP server. System design lives in [`docs/subgen.md`](docs/subgen.md).

## Non-negotiables

- **English only, everywhere in the repo.** Code, comments, logs, error messages, admin UI, docs, `CHANGELOG.md`, commit messages, and PR titles/descriptions must be English. Quick guard: `grep -rI '[А-Яа-я]'` returns empty (only operator-entered runtime store data may contain non-English text).
- **Secrets never in git.** Panel tokens/passwords, `SUBGEN_SECRET`, admin credentials, client UUIDs/keys, rendered subscriber configs (`examples/*.local.yaml`), `.env`, and `db/` stay out of git.
- **Prod safety (when operating live nodes):** Live panels serve real users — perform read-only recon first, and confirm externally visible or irreversible actions (deploy, Xray restart, live client/config edits).

## Commands

| Command | Purpose |
|---|---|
| `go run ./cmd/migrate` | Apply pending SQLite migrations (`migrations/NNNN-*.sql`) |
| `go run ./cmd/service` | Run HTTP/MCP server locally (`http://127.0.0.1:2097/admin`) |
| `make generate` | Regenerate all mocks (`mockgen`) and `ogen` server (`internal/oas`) |
| `go generate ./internal/oas/` | Regenerate only the `ogen` server from `openapi/` |
| `make lint` | Run pinned `golangci-lint` in Docker (matches CI) |
| `make test` | Run unit tests (`go test -race ./...`) |
| `make integration` | Run SQLite repository tests (`-tags integration`) |
| `make apitest` | Run black-box API suites against real 3x-ui in Docker |
| `make all` | Full pre-push gate: `generate` + `lint` + `test` + `integration` + `apitest` |
| `openspec validate --specs --strict` | Validate OpenSpec behavioral specs in `openspec/specs/` |

## Architecture at a glance

```
cmd/{service,migrate,subctl,crons/refresh-rules}  — entrypoints (composition root in cmd/service)
internal/config/              — static env/.env loader + validation (never passed past main)
internal/entity/              — shared domain types & sentinel errors (no I/O)
internal/mihomo/              — mihomo config schema, decode/validate, catalogs + render/
internal/clients/xui/         — thin 3x-ui HTTP adapter (private wire DTOs -> entity)
internal/repository/<entity>/ — SQLite repos (configs, nodes, oauth, routing, status, users) + dberr
internal/service/<area>/      — business logic (fleet, mihomocfg, nodes, oauth, ruleset, sublinks, substatus, xuipanel)
internal/usecase/users/       — multi-repo/panel user provisioning orchestration
internal/handlers/<action>/   — one package per ogen operation + api/ composite + web/ SPA static
internal/mcp/{server,oauthhttp,tools/<area>/} — Streamable HTTP MCP server (/mcp) & typed subgen_* tools
migrations/                   — forward-only SQLite DDL (0001-init.sql + NNNN-*.sql)
openapi/ & internal/oas/      — OpenAPI contract & ogen-generated router/types
apitest/                      — black-box testify suites (auth, config, mcp, nodes, sub, users)
```

### Core invariants (apply to every change)

- **Top-down dependencies:** `handlers | mcp/tools -> usecase/service -> repository | clients`. Lower layers never import upper layers. No `App` oracle — wire everything in `cmd/service/main.go`.
- **Static config only:** `internal/config` is read in `main`; pass concrete primitive fields into constructors, never `*config.Config`. No DB-backed config or default seeds.
- **Strong types & numeric IDs:** Prefer typed constants over magic strings; never inspect string contents (`strings.Contains` / `HasPrefix`) for semantics. Cross-boundary entity references use numeric IDs (exception: `inbound_port` matches external 3x-ui inbounds).
- **Private `contract.go` + mockgen:** Every package declares narrow private interfaces for its dependencies named `<entity>Repo`, `<entity>Service`, or `<entity>Client` (no abstract role names like `creator`/`subLinker`). Only exported methods are tested directly.
- **Sentinel errors & handler-only logging:** Domain errors are sentinel constants in `internal/entity` or `internal/mihomo` (never interpolate values, never put human text in lower layers). Lower layers wrap technical errors (`fmt.Errorf("dep.Method: %w", err)`). Handlers map known sentinels to typed 4xx with local English constants (`slog.Warn`) and return infra errors as 5xx (`slog.Error`); DB errors are never 400.
- **OpenAPI + ogen only:** Never register HTTP routes by hand (only `/admin/static/*` sits beside the ogen root on `http.ServeMux`). Put contract shape in `openapi/`, value validation in the service layer.
- **API-to-MCP parity in the same PR:** Every operator-facing Admin API, `entity`, `mihomo`, or service change must evaluate and update `internal/mcp/tools/*`, error classifiers, unit tests, `apitest/mcp/`, and docs/specs in the same PR.
- **Comments explain *why* at the point of surprise:** Don't put all rationale only in function doc comments — place concise inline comments directly above non-obvious branches, ordering dependencies, protocol/client quirks (Mihomo, ClashMi, 3x-ui), and subtle invariants so a reader scanning the implementation immediately sees *why* that line exists and what breaks if it is removed or reordered. Skip comments that merely restate what the code does.

## Working on a change — worktree, branch, PR

Never edit or push directly on `main`. Every change uses its own in-repo worktree under `.worktrees/` (gitignored):

1. Create a worktree off clean `main`:
   `git worktree add -b <type>/<slug> .worktrees/<slug>` (`<type>` in `feat`/`fix`/`chore`).
2. Do all edits and commits inside `.worktrees/<slug>`.
3. Run `make all` before pushing and confirm every check is green.
4. Open a PR into `main` (squash-merge) with a `CHANGELOG.md` entry (and an OpenSpec change if non-trivial).
5. **When opening a PR from an automated agent session, append the originating agent session ID on its own final line at the end of the PR description (`<session_id>`), with no extra label or commentary.**
6. After merge, remove the worktree and branch: `git worktree remove .worktrees/<slug>`.

## Documenting changes

- **`CHANGELOG.md`:** One reverse-chronological entry per PR (`## YYYY-MM-DD — <short title> (#<PR>)` + 1–2 lines + link to archived OpenSpec change if any). No version sections (continuous deploy).
- **OpenSpec (`openspec/`):** Use for non-trivial changes with design trade-offs (`proposal.md`, `design.md`, `tasks.md`, spec deltas) via `/opsx:*` (`propose` -> `apply` -> `archive`) or the `openspec` CLI. Keep `openspec/specs/<capability>/spec.md` in sync and validate with `openspec validate --specs --strict`. Do **not** add ADRs (OpenSpec replaced `docs/decisions/`). Trivial changes need only a `CHANGELOG.md` line.

## Detailed guides & project skills

Load the matching skill or reference doc when working in that area:

| Area | Skill / Reference |
|---|---|
| Go layers, `entity`, `clients`, `contract.go`, errors, `mihomo` & `ConfigKind` | [`.agents/skills/subgen-go-architecture/SKILL.md`](.agents/skills/subgen-go-architecture/SKILL.md) |
| OpenAPI + `ogen` HTTP handlers, validation, `slog`, black-box `apitest` | [`.agents/skills/subgen-http-handler/SKILL.md`](.agents/skills/subgen-http-handler/SKILL.md) |
| Built-in MCP server, API parity, scopes, schemas, `ToolError` | [`.agents/skills/subgen-mcp-parity/SKILL.md`](.agents/skills/subgen-mcp-parity/SKILL.md) |
| SQLite migrations (`NNNN-*.sql`, `.notx.sql`, forward-only DDL) | [`.agents/skills/subgen-db-migration/SKILL.md`](.agents/skills/subgen-db-migration/SKILL.md) |
| Admin Vue 3 SPA, static serving, Monaco/UMD order, Ant dark theme | [`.agents/skills/subgen-frontend-ui/SKILL.md`](.agents/skills/subgen-frontend-ui/SKILL.md) |
| Go unit tests (table-driven, `testify`, `gomock`, `buildXxxMock`) | [`.agents/skills/go-unit-tests/SKILL.md`](.agents/skills/go-unit-tests/SKILL.md) |
| OpenSpec workflow (`/opsx:*`) | [`.agents/skills/openspec-propose/SKILL.md`](.agents/skills/openspec-propose/SKILL.md) (and sibling `openspec-*` skills) |
| 3x-ui v3 API quirks, client identity model, local troubleshooting | [`docs/xui-and-ops.md`](docs/xui-and-ops.md) |
| Built-in MCP server, OAuth 2.1 security, client configs | [`docs/mcp.md`](docs/mcp.md) |
| Production deployment, Docker Compose, reverse proxy & TLS, `subctl` | [`docs/deployment.md`](docs/deployment.md) |

## Maintaining agent instructions (3-tier rule)

Keep root `AGENTS.md` **under 10 KB (~150 lines)** so it stays well below tool truncation limits (e.g., Antigravity's 24 KB per-file cap):

1. **Root `AGENTS.md`** — universal rules needed on every task (language, commands, core invariants, git/PR/session-ID/CHANGELOG workflow, index).
2. **Project skills (`.agents/skills/<name>/SKILL.md`, symlinked in `.claude/skills/`)** — domain and procedural checklists loaded on demand.
3. **Reference docs (`docs/*.md`)** — operational runbooks, external API quirks, and architecture deep-dives linked from `AGENTS.md` or skills.
