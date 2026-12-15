# Changelog

subgen changes — one entry per PR, reverse-chronological. Non-trivial changes link to an
archived OpenSpec change in [`openspec/changes/archive/`](openspec/changes/archive/) (the former
ADR catalog was removed; older entries below still mention their ADR by number). The rule and
format are in [`AGENTS.md`](AGENTS.md) (section "Documenting changes"). There are no versions/tags:
the service is not released, deploy is continuous.

## 2026-12-15 — Unified backend config diagnostics, hidden-YAML info indicators, and minimalist Admin UI cues (#187)

Introduce structured, server-authoritative Mihomo configuration diagnostics across `POST /admin/api/config/mihomo/validate`, `subgen_validate_mihomo_config` (MCP), and the Admin SPA. Split diagnostics into three explicit registries (`CollectErrors`, `AnalyzeWarnings`, `AnalyzeInfos`) backed by a single catalog of `{title, template}` message templates in `internal/mihomo/`: collect all validation errors across every section (including ordered-group `ErrGroupInboundBeforeStatic` and DB inbound/alias conflicts), non-blocking `MATCH` reachability and user-scoped `PASS` + `blockUnsupportedUDP` + `udp: false` leak warnings, and `info` indicators describing hidden YAML entities synthesized by the renderer (`hidden GLOBAL`, static alias wrappers, direct inbound rule wrappers, and generated UDP guards). Replace stacked banners, colored left rails, and multi-pill badges in the Admin config editor with a single compact `<diag-cue>` per item (`×` error, `!` warning, ghost `✦` info), unified hover-intent/click-to-pin rich popovers with automatic token formatting, and compact `<diag-summary>` jump menus in section headers and the sticky savebar.

## 2026-12-09 — Remove live-breaking group inbound wrappers and enforce ordered group validation (#185)

Remove all hidden per-inbound wrapper groups from proxy-groups (`needsOrderedInboundWrappers`, `ensureNamed`, `UsesNamedInboundWrappers`) and the synthetic `__subgen_inbound_<id>__` leaf proxy name introduced in #163/#182, which froze group membership/order against live proxy-provider updates and produced broken chains (`<wrapper> -> __subgen_inbound_<id>__`), `Selector` types, and disabled per-node delay tests in ClashMi. In ordered groups (`select`, `fallback`, `relay`), trailing `DIRECT` and `REJECT` members (with optional aliases) are now emitted natively inside `use: [group-<name>]` so groups like `[VLESS, Hysteria2, "No VPN" (DIRECT)]` stay 100% live and wrapper-free; placing an `inbound` before a static-only member (nested `group`, `PASS`, `REJECT-DROP`, `REJECT-NO-DROP`) is now rejected during editing (schema-driven `preservesOrder` / `canLiveInProvider` inline validation in the admin SPA) and on save/validate (`ErrGroupInboundBeforeStatic` across HTTP API and MCP). Per-inbound `/proxies/inbounds/{id}` providers remain exclusively for direct top-level `PolicyInbound` routing rules and again render the subscriber's human display name/alias. See [`openspec/changes/archive/2026-12-09-remove-ordered-inbound-wrappers/`](openspec/changes/archive/2026-12-09-remove-ordered-inbound-wrappers/).

## 2026-12-09 — Preserve exact member order in mixed `select` proxy-groups (#182)

Extend `PreservesMemberOrder()` to `select` alongside `fallback` and `relay` (adding `SupportsDefaultSelected()` and `UsesNamedInboundWrappers()` predicates on `ProxyGroupType`) so mixed `select` groups where an inbound precedes a static member (e.g. `[VLESS, Hysteria2, DIRECT]`) render every member into `proxies:` in exact operator order instead of letting Mihomo place static `proxies:` before `use:` providers. Each subscriber-available inbound in such a group is wrapped in a deduplicated `hidden: true` `select` group named with its effective display name (member alias > inbound alias > node inbound name) backed by the shared live `/proxies/inbounds/{id}` provider, while static-first and pure-inbound `select` groups keep native `use:` with zero wrappers and `fallback`/`relay` keep anonymous `_inbound_<id>` wrappers so they never shadow leaf proxies in sibling groups on ClashMi. Emit the single leaf proxy inside `/proxies/inbounds/{id}` under the reserved internal name `__subgen_inbound_<id>__` (reserving the `__subgen_` prefix for all group/inbound/alias names) so hidden wrapper names can never match `group.now` and trigger recursion loops in clients like ClashMi; simplify `InboundProxyAlias` to `HasInboundProxyProvider`, include wrapped `select` display names in `subscriptionDraftDigest`, and drop the now-unreachable `autoFirstInbound` workaround. See [`openspec/changes/archive/2026-12-09-select-member-order/`](openspec/changes/archive/2026-12-09-select-member-order/).

## 2026-12-09 — Track latest 3x-ui v3.x release and run symmetric panel matrix in apitest

Updated `apitest/Makefile` to dynamically resolve `SUBGEN_APITEST_PANEL2_VERSION` to the newest published stable `v3.x.y` `MHSanaei/3x-ui` image (pinning major `v3` with fallback to `v3.12.0`), and added `api.RunPanelMatrix` so all panel-dependent API test suites (`nodes`, `users`, `sub`, `mcp`) run symmetrically across both `[(v3.1.0, v3.latest), (v3.latest, v3.1.0)]` orientations.

## 2026-12-09 — Upgrade Go toolchain to 1.27 and golangci-lint to v2.16.0

Bumped the Go version directive in `go.mod` to `1.27.0`, updated the `Dockerfile` builder image to `golang:1.27-alpine`, upgraded the pinned `golangci-lint` container in `Makefile` to `v2.16.0`, and updated Go version prerequisites in `README.md` and `CONTRIBUTING.md`.

## 2026-12-09 — Canonicalize agent skills, fix integration test coverage, tighten `.dockerignore`, and standardize Compose v2 filenames

Moved `go-unit-tests` and `openspec-*` skills into `.agents/skills/` with relative symlinks in `.claude/skills/`, replaced `CLAUDE.md` with a symlink to `AGENTS.md`, fixed the stale `nodeService.New` call in `internal/handlers/sub/offline_integration_test.go`, expanded `make integration` (`./...`) and `.golangci.yaml` (`integration` build tag) so CI and lint cover all integration tests, tightened `.dockerignore` to exclude docs/specs/agent metadata from the Docker build context, and renamed `docker-compose.yml` / `docker-compose.prod.yml` to `compose.yml` / `compose.prod.yml` to match `compose.cron.yml`.

## 2026-12-09 — Fix doc/code drift, Docker+Caddy guide, FAQ, and community health files

Fixed required environment variable documentation (`SUBGEN_ADMIN_PASSWORD` and `SUBGEN_PUBLIC_BASE`) across `README.md` and `.env.example`, corrected the Docker Compose + Caddy reverse-proxy and `SUBGEN_TRUSTED_PROXIES` guidance in `docs/deployment.md` and `docs/mcp.md`, clarified MCP session revocation (`Admin API` / `subctl`) and `subctl` runtime availability, replaced the `0644` TLS key permission comment in `docker-compose.prod.yml` with least-privilege `0640`/`0600` guidance, wrapped the README logo in `<h1>`, added an FAQ and `subconverter`/`Sub-Store` comparison, synced `CONTRIBUTING.md`, `AGENTS.md`, and `.github/ISSUE_TEMPLATE/config.yml`, added `.github/dependabot.yml` and `CODE_OF_CONDUCT.md`, and replaced a residual domain in `internal/mihomo/render/render_test.go`.

## 2026-12-09 — Overhaul README, docs, branding, and GitHub community standards

Rewrote `README.md` into a streamlined, visitor-first showcase with a shared vector SVG wordmark (`internal/handlers/web/static/logo.svg`, reused in the admin header, login page, and README alongside a light-theme variant), an animated WebP hero UI carousel, a problem/solution & stack compatibility overview (`MHSanaei/3x-ui >= 3.1.0`), a dedicated MCP & OAuth 2.1 showcase (prompts, 39-tool matrix, security model, client snippets), a 15-second local Quick Start, and fresh Retina screenshots in a collapsible UI tour. Split and modernized `docs/` (`docs/mcp.md`, `docs/deployment.md`, `docs/subgen.md`, `docs/xui-and-ops.md`), removed operator-specific host/domain references across docs and placeholders, refreshed `docs/img/social-preview.png` (`1280x640`), updated `CONTRIBUTING.md` and `AGENTS.md`, and added `SECURITY.md`, GitHub issue forms, and a PR template.

## 2026-12-09 — Revert rematch UDP guards on PASS select groups

Revert #167 so rendered Mihomo subscriptions once again never emit top-level `proxies:` or `type: rematch` outbounds. Emitting top-level `proxies:` triggered ClashMi's default `appendApplePushRules` on iOS/macOS to pull synthetic `rematch` entries into the `Apple Push Notification` URLTest group, and `type: rematch` causes a hard config parse error on Mihomo cores older than `v1.19.28`. Returns `blockUnsupportedUDP` behavior on `PASS`-capable groups to #166 (skip adjacent UDP guards on `PASS`-capable targets while keeping UDP rejection guards on all other rules).

## 2026-12-08 — Guard aliased non-PASS group options inside PASS-capable select groups via Mihomo rematch (#167)

When `blockUnsupportedUDP` is enabled, render each aliased non-`PASS` group member inside a `PASS`-capable `select` group as a top-level Mihomo `type: rematch` proxy (Mihomo `>= 1.19.28`) targeting a deduplicated `udp-guard-rematch-N` sub-rule (`MATCH,<targetGroup>`, `NETWORK,UDP,REJECT`) instead of a hidden selector. This preserves `PASS` fallthrough on the parent rule for both TCP and UDP while still rejecting unsupported UDP when a `udp: false` outbound is selected inside the aliased group (eliminating UDP leaks to later rules or `DIRECT` on upper `MATCH` or service-toggle rules). Include generated `proxies:` entries in `DeliveryDigest` hashing while keeping `proxies:` omitted for configs without guarded `PASS` groups.

## 2026-12-08 — Allow non-last MATCH rules and skip UDP guards on PASS-capable groups (#166)

Allow top-level `MATCH` rules at any position (so operators can place an upper `MATCH` toggle targeting a `select` group with `PASS` before regular routing rules and a trailing catch-all `MATCH`, while keeping a non-blocking Admin UI warning when a non-last `MATCH` cannot reach `PASS` or the last rule is not `MATCH`). Remove the hard `ErrUDPGuardPass` save rejection and instead skip generated `UDP,REJECT` guards solely for rules whose target group directly or transitively contains `PASS`, keeping UDP leak protection active on all other rules including the final `MATCH`.

## 2026-12-08 — Remove obsolete mixed fallback-order warning in admin UI (#165)

Remove the outdated client-side warning in `internal/handlers/web/static/app.js` claiming Mihomo tests groups and built-in actions before inbounds in `fallback` groups, now that #163/#164 preserve exact operator member order via hidden `_inbound_<id>` wrappers.

## 2026-12-08 — Simplify hidden inbound wrappers and add `empty-fallback: REJECT` (#164)

Remove redundant provider-level `health-check:` from synthesized `inbound-<id>` providers (parent `fallback` groups in Mihomo already probe `_inbound_<id>` directly per test URL, so one `_inbound_<id>` wrapper and one `inbound-<id>` provider now serve all rules and groups for the same inbound without duplicate health-check probes). Emit `exclude-filter: ^__subgen_empty__$` and `empty-fallback: REJECT` on synthesized `_inbound_<id>` wrappers so revoked inbounds fail closed on Mihomo v1.19+ (immediately failing over in `fallback` groups even when the probe URL is reachable via `DIRECT`) while degrading gracefully on older clients.

## 2026-12-08 — Support hidden proxy-groups and preserve member order in mixed fallback/relay groups (#163)

Add an optional `hidden` flag (`migrations/0028-group-hidden.sql`, OpenAPI, MCP `GroupDTO`, and config editor checkbox) to emit Mihomo's `hidden: true` on any operator-defined proxy-group (useful for transparent automatic `fallback` or `relay` groups). Preserve exact operator-defined member order in mixed `fallback` and `relay` groups where an inbound precedes a static member (`group`, `DIRECT`, etc.) by wrapping each subscriber-available inbound in a hidden `_inbound_<id>` `select` group backed by its live `/proxies/inbounds/{id}` provider (deduplicated with direct inbound rule wrappers and isolating distinct cache paths per health-check probe), avoiding Mihomo's implicit `proxies:`-before-`use:` reordering without sacrificing live proxy updates.

## 2026-12-08 — Manage dynamic outbound proxies in admin UI and MCP (#155)

Add an SQLite-backed outbound proxies registry (`http://`, `https://`, `socks5://`, `socks5h://`, with separate optional username/password fields, bullet-masked display URLs, and a lazy password reveal eye toggle via `POST /admin/api/proxies/password`) edited live from a new `Proxy` dialog in the admin header (with a `Test` reachability/handshake button, synchronized in both the node and rule-provider editors) and via scoped MCP tools (`subgen_list_proxies` with optional `mcp:admin` `show_password`, `subgen_save_proxy`, `subgen_delete_proxy`, `subgen_test_proxy`, plus `proxy_ids` on node, Mihomo config, and provider-check tools) without restarting the service or the mirror-refresh cron. Operators can assign proxies to specific 3x-ui panels and mirrored external rule-providers, toggle them on/off without deleting, and attach multiple overlapping proxies to any target (selecting one uniformly at random per outbound request). [OpenSpec change](openspec/changes/archive/2026-12-08-outbound-proxies/).

## 2026-12-08 — Refactor AGENTS.md into a 3-tier progressive-disclosure structure

Shrink root `AGENTS.md` from ~40 KB (571 lines) to under 10 KB so it stays well within agent rule size limits, resolve contradictions (`web.UserMessage`, English-only error messages), remove stale references, extract domain/procedural checklists into `.agents/skills/subgen-*` (with bidirectional symlinks to `.claude/skills/`), and move 3x-ui API quirks and operator runbook notes to `docs/xui-and-ops.md`.

## 2026-12-08 — Support explicit `default-selected` member on select proxy-groups (#161)

Persist an optional `is_default` flag on `select` proxy-group members (`migrations/0026-group-member-default.sql`, OpenAPI, MCP, and config editor) so operators can choose any member as Mihomo's `default-selected` independently of display order, while keeping automatic `default-selected` fallback for mixed `select` groups where an inbound precedes static entries. Highlight the active default row in the admin UI with an interactive `default` hint badge and hover `set default` toggle on other members.

## 2026-12-08 — Support inbound public port override (#153)

Add an optional `public_port` (`PublicPort`) override on `node_inbounds` (exposed across Admin API, UI with `Port on panel` / `Public port` help hints, and MCP `subgen_list_nodes` / `subgen_get_node` / `subgen_save_node`) so inbounds sitting behind an L4 SNI proxy (e.g. Caddy L4 on `443/TCP` forwarding to 3x-ui on `24446/TCP`) keep matching 3x-ui by `inbound_port` while rendering `public_port` in Mihomo subscriptions.

## 2026-12-08 — Harden input validation across Mihomo config, nodes, and admin UI (#159)

Enforce positive refresh intervals on rule-providers and proxy-group health checks, validate health-check URLs and non-negative tolerances, reject control characters and syntax-breaking values on routing rules (including typed checks for CIDR/IPv6/port/network/ASN/DSCP/regex matchers), group member aliases, and profile titles, forbid reserved Mihomo policy names on proxy-groups and inbounds (plus group vs. unaliased inbound collisions), unify strict draft validation through `mihomo.ValidateDraft`, and add matching inline validation in the admin SPA (config warnings, rule-provider modal, user modal, and node modal).

## 2026-12-08 — Add MCP render tools for live proxy-providers and authored rule-providers (#158)

Add `subgen_render_user_proxy_provider` (`scope`: `all`, `group`, `inbound`) and `subgen_render_user_rule_provider` read-only MCP tools to inspect rendered live proxy-provider YAML and authored classical rule-provider text without recording client fetches.

## 2026-12-08 — Allow clicking to pin help and admin-note popovers (#157)

Allow clicking any help `?` icon or user admin-note icon in the admin UI (on desktop as well as touch) to pin its popover open so text can be selected and copied. Clicking outside the popover, pressing Escape, or clicking the icon again unpins it back to show-on-hover behavior.

## 2026-12-08 — Deliver subscriber proxies via live proxy-providers (#156)

Deliver Mihomo subscriber nodes through server-filtered per-group and per-inbound HTTP `proxy-providers` (`/sub/{kind}/{token}/proxies*`) with configurable refresh interval, health-check propagation, hidden wrapper groups for direct inbound rules, and `direct` cache-eviction fallback on revocation. [OpenSpec change](openspec/changes/archive/2026-12-07-live-proxy-providers/).

## 2026-12-08 — Built-in MCP server with OAuth 2.1 and security hardening (#154)

Add an opt-in stateless Streamable HTTP MCP server (`/mcp`, `SUBGEN_MCP_ENABLED`) with 33 typed, hierarchically scoped `subgen_*` tools (`mcp:read`, `mcp:write`, `mcp:admin`), a built-in OAuth 2.1 Authorization Server (RFC 9728/8414 discovery, RFC 7591 DCR, Double-Submit CSRF consent, PKCE `S256`, rotating refresh tokens with reuse detection, code-replay revocation, and optional static Bearer token), and session management via `/admin/api/mcp/sessions*` and `subctl`. Harden 3x-ui token reuse on node URL/path changes, disable HTTP redirects in the 3x-ui client, enforce connect-time public-IP SSRF protection and streaming memory limits on rule-provider checks and mirrors, sanitize `/sub` client headers, coalesce fleet reads, add `GOMEMLIMIT=256MiB`, and expose client-facing Hysteria2 passwords as plain editable fields in the admin API and UI. [OpenSpec change](openspec/changes/archive/2026-12-07-add-mcp-server/).

## 2026-12-07 — Author and serve live classical rule-providers (#150)

Allow operators to build and bulk-import classical rule-provider lists directly in Subgen and serve them live per subscription token at `/sub/{kind}/{token}/rules/{name}` without panel queries. [OpenSpec change](openspec/changes/archive/2026-12-07-authored-rule-providers/).

## 2026-12-07 — Track rendered delivery digests for subscription client freshness (#152)

Store a canonical SHA-256 digest of each delivered Mihomo subscription (rendered YAML sections plus profile headers) on `subscription_clients` and compare against the user's current locally rendered subscription when computing outdated client counts and Info status. Inbound, node host, user connection, credential, `PUBLIC_BASE_URL`, and renderer changes now surface as outdated even when the editor revision `vN` stays unchanged, while non-YAML edits (panel tokens, admin descriptions) leave clients current. [OpenSpec change](openspec/changes/archive/2026-12-07-delivered-subscription-digest/).

## 2026-12-07 — Show subscription clients in user details (#145)

Enable X-HWID in Clash Mi installation links. Show each client's user agent, hardware ID, last fetch and delivered profile revision. Keep the 32 most recently fetched pairs per user and engine. The directory labels empty fetch histories below Info. Info supports deleting one observation or clearing the list. Administrators can name devices by HWID for each user in the Device cell. Labels survive history cleanup. Saving a blank name or selecting Remove in the editor clears the label. The config editor shows the saved revision beside its title. [Subscription clients](openspec/changes/archive/2026-12-07-subscription-clients/) and [device names](openspec/changes/archive/2026-12-07-name-subscription-devices/).

## 2026-12-07 — Hide GLOBAL per subscription profile (#144)

Add an optional proxy-groups setting that marks GLOBAL hidden for compatible clients while preserving its routing choices. [OpenSpec change](openspec/changes/archive/2026-12-07-hide-global/).

## 2026-12-07 — Add aliases for proxy group members (#143)

Give a group member a custom label in the admin editor. Subscriptions render the label as a hidden selector pointing to the original target. [OpenSpec change](openspec/changes/archive/2026-12-07-group-member-alias/).

## 2026-12-07 — Add process path regex and nested no-resolve (#142)

Offer `PROCESS-PATH-REGEX` and preserve `no-resolve` on supported matchers inside logical rules. [OpenSpec change](openspec/changes/archive/2026-12-07-mihomo-nested-no-resolve/).

## 2026-12-06 — Configure inbound UDP support and generated rejection rules

Set UDP support per VLESS inbound and optionally generate UDP rejection rules per subscription config. [OpenSpec change](openspec/changes/archive/2026-12-06-inbound-udp-policy/).

## 2026-12-04 — Enforce only the minimum 3x-ui version (#135)

Keep 3.1.0 as the minimum stable release and select operation implementations for later versions without an upper bound. [OpenSpec change](openspec/changes/archive/2026-12-04-panel-compatibility/).

## 2026-12-04 — Index public reads and share admin panel observations (#136)

Index subscription digests and preserve immediate mirror edits while removing catalog scans on warm reads. Existing subscriptions require a manual digest backfill on upgrade. Coalesce panel observations across Users pages and prevent late polls from overwriting newer counters. [OpenSpec change](openspec/changes/archive/2026-12-04-optimize-read-paths/).

## 2026-12-04 — Select panel operations by installed 3x-ui version (#134)

Support mixed 3x-ui releases starting at 3.1.0 in the server and CLI. Validate the installed panel version during node registration. [OpenSpec change](openspec/changes/archive/2026-12-04-panel-compatibility/).

## 2026-12-04 — Refresh persistent rule mirrors from Docker cron (#137)

Serve the last saved rule file at any age, including during an origin outage. A separate cron job checks for missing or expired mirrors every five minutes. Compose applies pending database migrations before starting the API and cron. [Mirror design](openspec/changes/archive/2026-12-04-scheduled-rule-mirrors/) and [migration design](openspec/changes/archive/2026-12-04-docker-migration-step/).

## 2026-12-02 — Fix the VLESS deployment lint gate (#133)

Apply the import grouping and statement spacing required by the deployment linter.

## 2026-12-02 — Store VLESS settings at registration (#132)

Register VLESS inbounds with panel import or manual connection parameters, including XHTTP path, mode and host. Newly provisioned bindings serve subscriptions from SQLite and remain available during management API outages. [OpenSpec change](openspec/changes/archive/2026-12-02-stored-vless-settings/).

## 2026-12-02 — Copy and edit blocks across Mihomo configs (#131)

Select, copy, paste, delete and undo structured blocks across config drafts. Pasting rules can bring along missing groups and providers after confirmation. [OpenSpec change](openspec/changes/archive/2026-12-02-config-block-editing/).

## 2026-12-02 — Apply mirror changes live and personalize subscription names (#130)

Mirrors follow config edits immediately and retain the last successful download. Profiles include the subscriber name. The editor prepends new items, sorts inbound lists and shows assigned inbounds in personal alias tables. [OpenSpec change](openspec/changes/archive/2026-12-02-live-provider-cache-and-profile-prefixes/).

## 2026-12-02 — Set subscription proxy names per Mihomo config (#128)

Each config owns its inbound names. The editor uses those names in routing selectors and marks inbounds outside the selected user's assignments as unavailable. [OpenSpec change](openspec/changes/archive/2026-12-02-config-inbound-names/).

## 2026-12-02 — Load user traffic independently of the directory (#127)

The directory loads from SQLite while panels report traffic in parallel. The user editor shows missing panel clients, and deletion requires the exact username. [OpenSpec change](openspec/changes/archive/2026-12-02-users-live-stats/).

## 2026-12-02 — Redesign admin dialogs and the node editor (#126)

The node editor groups panel and inbound settings and labels all Hysteria2 fields. Admin dialogs share keyboard navigation, responsive layouts and persistent actions. [OpenSpec change](openspec/changes/archive/2026-12-02-admin-dialogs/).

## 2026-12-02 — Use inbound names as labels and preserve Hysteria2 passwords on edits (#125)

The admin UI and subscriptions use the fleet-wide unique inbound name. The migration stores each existing proxy label as its inbound name. Node edits preserve each blank Hysteria2 password independently. [OpenSpec change](openspec/changes/archive/2026-12-02-inbound-labels-and-secrets/).

## 2026-11-30 — Enable hybrid key exchange for Mihomo REALITY proxies (#124)

VLESS REALITY proxies now advertise X25519MLKEM768 so subscribers can authenticate to updated Xray servers.

## 2026-06-28 — Move the unit-test convention into a skill (#122)

Extracted the unit-test rules out of `AGENTS.md` into a tracked **`go-unit-tests` skill**
(`.claude/skills/go-unit-tests/`); `AGENTS.md` now references the skill as the source of truth
for the table-driven / `testify` / `gomock`-from-`contract.go` convention instead of
duplicating it inline.

## 2026-06-28 — Migrate to OpenSpec (#121)

Adopted [OpenSpec](https://github.com/Fission-AI/OpenSpec) (the `spec-driven` schema) as the
planning and change-documentation process, replacing the ADR catalog (the `CHANGELOG` stays).
Seeded a full spec baseline under `openspec/specs/` (12 capabilities, validated by
`openspec validate --specs --strict`), added the `/opsx:*` workflow under `.claude/` (narrowed the
`.claude` gitignore so it is tracked), rewrote the process in `AGENTS.md` / `CONTRIBUTING.md` /
`README.md`, and **removed the `docs/decisions/` ADR catalog** (kept in git history). The
migration's own rationale lives in `openspec/changes/archive/2026-06-28-adopt-openspec/`.

## 2026-06-28 — Feature worktree workflow (#120)

Documented the per-feature workflow in `AGENTS.md`: every feature/fix is developed in its
own git worktree under `.worktrees/<slug>` on its own branch (branch → commit → push → PR;
never edit `main` directly). Added `.worktrees/` to `.gitignore` so those in-repo checkouts
never pollute `git status`.

## 2026-06-19 — Responsive admin UI: phones, tablets, ultrawide (#115)

Made the admin panel usable on every screen size — mini-phones (320px) through ultrawide.
Almost all of it is static (`internal/handlers/web/static/{app.css,app.js,index.html}`); the
only Go change is a one-line dev tweak (below). The desktop (≥992px) is visually unchanged.
The navbar collapses into a hamburger below `lg` (the tabs became `<button>` for keyboard
use); the Users/Nodes tables turn into `data-label` cards below 992px (two-up on tablets via
CSS-grid, the table returns at ≥992px), with the user description shown inline on a card
rather than a floating tooltip and Bootstrap's row-hover cell tint dropped on cards; the
config constructors stack below 768px; touch gets bigger tap targets while inputs keep their
normal size (no 16px bump — it had blown the dense config selects/inputs out of proportion);
hover popovers open on tap (`:focus-within`); modals scroll their body only (header/footer
pinned); Monaco no longer traps page scroll; and the container widens on ultrawide.
`render.go` now serves the dev `SUBGEN_STATIC_DIR` assets with `Cache-Control: no-cache` so a
live edit shows on a plain reload. Verified with a real browser at
320/360/500/768/850/1024/1280/1600px (no horizontal overflow, no desktop regression).

## 2026-06-18 — public-ready: README overhaul, MIT license, English docs & UI (#117)

Prepared the repository for a public release. Rewrote `README.md` for newcomers (a clear
"what/why" hook, a Features list, a screenshot gallery, an env-var table) and fixed a stale
`gorilla/mux` mention. Added a `LICENSE` (MIT) and `CONTRIBUTING.md`. Translated everything
human-facing to English — `AGENTS.md`, `CHANGELOG.md`, all ADRs, `apitest/README.md`,
`docs/subgen.md`, the admin UI (`internal/handlers/web/static/`), and all user-facing
handler/error messages (unit tests and `apitest` assertions updated in lockstep). See
ADR-0009.

## 2026-06-17 — Subscription: a popup of links from the backend (raw URL + clashmi deeplink) (#116)

The "Subscription" column in the users list now opens a popup with a list of copyable links
instead of a single Mihomo button: currently the raw Mihomo subscription URL and the deeplink
`clashmi://install-config?url=<enc>&name=<title>&overwrite=false`. The set of links and their
titles come entirely from the backend — a new `internal/service/sublinks` service owns the
catalog and the frontend hardcodes nothing (adding an engine/app = one catalog line); the popup
shows only the title and a "Copy" button (the value is private). The `sub` shape in
`GET /admin/api/users` changed from `{id,url}` to `{links:[{title,value}]}`; the clashmi
deeplink's `name` = the profile title of the user's effective (custom, else base) config. See
ADR-0008.

Also in this PR: the "Subscription settings" block was moved to the top of the "Mihomo config"
tab; leftover githooks were removed (the `make hooks` target and the local `core.hooksPath` — the
`.githooks/` directory was deleted earlier); per review, the interface naming in every
`contract.go` was aligned with the concrete dependency (repo → `<entity>Repo`, service →
`<entity>Service`, client → `<entity>Client`) instead of role names
(`subLinker`/`configResolver`/`creator`/…); the rule is recorded in `AGENTS.md`. Linting was
reduced to a single source of truth: `make lint` runs golangci-lint in the pinned Docker image
`golangci/golangci-lint`, and **CI (`ci.yml`/`deploy.yml`) now calls the same `make lint`**
instead of `golangci-lint-action`, so local and CI lint don't drift. The platform is host-native
(CI amd64 / Apple Silicon arm64): all enabled linters are arch-independent on 64-bit, so the
result is identical without emulation (max speed); the module/analysis cache lives in the
gitignored `.lintcache/` (on CI via `actions/cache`). This closed the previous `wsl_v5` mismatch.

## 2026-06-16 — mihomo logical rules (AND/OR/NOT) with a recursive tree UI (#114)

A routing rule can now use the logical operators `AND`/`OR`/`NOT` with arbitrarily
nested sub-rules. The rule was made recursive (`RoutingRule.Children` — of the same
structure, `Target` optional: a sub-rule has none), without a separate "condition" entity;
storage is the self-referential `mihomo_routing_rules` (`parent_id`), not a JSON blob. The renderer emits the
nested syntax verbatim (`AND,((NETWORK,UDP),(DST-PORT,443)),REJECT-DROP`). Four
matchers were added for parity with the wiki (`SRC-IP-ASN`, `SRC-IP-SUFFIX`, `PROCESS-PATH-WILDCARD`,
`PROCESS-NAME-WILDCARD`) and `sub-rules` in `GeneratedKeys` (the operator can no longer set this
section in the base YAML). Sub-rules carry no `no-resolve` (mihomo does not parse it for them). UI —
a recursive tree constructor; SUB-RULE is not implemented. Schema — migration
`migrations/0004-mihomo-rule-children.notx.sql`. See
ADR-0006.

## 2026-06-11 — Strict mihomo references: RULE-SET → rule-provider by id (#17)

`RoutingRule` no longer stores the provider name as a string in `value` — `RULE-SET` references a
rule-provider by surrogate id (`provider_id` FK); the save input and domain/read were split into
separate types (a draft with indices vs a domain with real ids), which removes the double meaning of
`PolicyRef.GroupID`. Optional fields (`value`/`interval`/`tolerance`/`lazy`/`noResolve`) are
pointers. The schema is migrated by the runner (`migrations/0003-strict-mihomo-refs.notx.sql` —
rebuild with FK off outside a transaction). See ADR-0005.

## 2026-06-11 — User: optional description for the admin panel (#15)

A user gained an optional free-text description (`*string`, nillable;
visible only in the admin UI): set on create/edit, shown as an icon with a
tooltip in the table. The `users.description` column (nullable) is added by migration
`migrations/0002-users-description.sql` via the runner. Service inputs were moved into the structs
`entity.UserCreateParams` / `entity.UserEditParams` (removed `entity.ConnectionSelection`).
See ADR-0004.

## 2026-06-11 — Request validation — in the service layer, not in OpenAPI (#19)

All value-constraints (`minLength`/`minItems`/`minimum`) were removed from `openapi/*.yaml` —
ogen no longer generates server-side value validators (the generic, vague 400). Validation is
in the service layer via sentinel errors (`entity.ErrValidation*`), the handlers are thin. A
`internal/service/nodes` was introduced (node validation + save/delete); node validation and `web.ValidateNode`
moved there. Inbound referential integrity is **not pre-checked** — it is held by the DB FK
(RESTRICT), the repository translates a violation into `entity.ErrInboundReferenced`. An empty
provider-check URL is not a special case (nor is a malformed URL → `RulesetCheckUnreachable`). Surrogate ids
(PK) are **not** validated (a nonexistent id → not-found). Handler message texts were made
public and are imported in apitest (no duplication). In tests `gomock.Any()` was kept
only for the context — the other arguments are checked exactly (matchers for random uuid/subId).
`required`/`type`/`format` were kept (the contract shape). See
ADR-0003.

## 2026-06-11 — Ordered migration runner (#18)

Manual `*.manual.sql` was replaced by the runner `migrations.Apply` (`repository.Open` calls it
instead of `ExecContext(Schema)`): `0001-init.sql` — the immutable baseline, then `NNNN-*.sql`
by name, the application fact — in `schema_migrations`, each migration in a transaction,
fail-fast + log. Connection PRAGMA (incl. `journal_mode=WAL`) moved into the DSN. The section on
migrations in `AGENTS.md` was rewritten. See ADR-0002.

## 2026-06-11 — Documenting convention: CHANGELOG + ADR (#16)

Introduced `CHANGELOG.md` (this file) and the ADR catalog `docs/decisions/`; the rule is recorded in
`AGENTS.md`. The format "one entry per PR, no versions" was chosen.
See ADR-0001.
