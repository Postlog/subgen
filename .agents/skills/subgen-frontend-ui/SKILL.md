---
name: subgen-frontend-ui
description: >-
  Use when editing the admin SPA in internal/handlers/web/static/ (index.html, app.js,
  config-editor.js, app.css, login.html) or static asset serving in internal/handlers/web/.
---

# subgen Admin SPA & Frontend Conventions

## Architecture & local live-reload

- The backend exposes pure JSON endpoints (`/admin/api/*`) plus static files — there are no server-side HTML templates.
- The frontend is a minimal **Vue 3 (global build, no bundler)** SPA in `internal/handlers/web/static/`:
  - `index.html`, `login.html`, `app.js`, `config-editor.js`, `app.css`
  - Vendored libs: `vue.global.prod.js`, `sortable.min.js`, `js-yaml.min.js`, `bootstrap.min.css`
- **Static serving (`internal/handlers/web/render.go`):** Defaults to `//go:embed static` for a self-contained image. Set `SUBGEN_STATIC_DIR=internal/handlers/web/static` in `.env` during local development so CSS/JS edits appear on page reload without rebuilding Go.
- **Syntax check after JS edits:** Run `node --check internal/handlers/web/static/app.js internal/handlers/web/static/config-editor.js`.

## Script load order & Monaco YAML editor

- Monaco (`monaco-editor@0.52.2`) loads lazily from CDN via AMD loader (`loadMonaco()`, dark theme `defineSubgenTheme`, `yaml` language).
- **Critical script order:** Vendored UMD libraries (`js-yaml.min.js`, `sortable.min.js`) MUST load **before** the Monaco AMD loader; otherwise UMD detects `define.amd` and registers as an AMD module instead of exposing globals.
- Live YAML validation uses debounced `jsyaml.load` -> Monaco markers (`setModelMarkers`, squiggle + hover) plus a status line (`line:col` + reason).

## Schema-driven builders (no hardcoding)

- The Mihomo Config tab (proxy-groups and routing-rules visual builders with drag-and-drop via SortableJS and shared `policy-picker`) **hardcodes nothing about Mihomo taxonomies**.
- Everything (`actions`, `ruleProvider`, `proxyGroup.types[]` + `items`, `rules.types[]` + `destinations`, `generatedKeys`) is fetched from `GET /admin/api/config/mihomo/schema`. `policy-picker` renders only the declared reference categories (`actions`, `inbounds`, `groups`).
- Config scope switching uses `?user=<id>` on read and `userId` in the save body (`All` = base config, `<nickname>` = personal custom snapshot via `/admin/api/config/mihomo/*`).
- Read endpoints return typed JSON; mutations read HTTP status + `{message}` (2xx) / `{errMessage}` (4xx).

## Visual design tokens (3x-ui v3+ / Ant Design 6 dark)

Keep all new UI elements strictly inside the existing CSS tokens in `app.css`:

- Page background: `#1a1b1f`
- Card surface: `#23252b` (border radius `12px`)
- Header: `#15161a`
- Modal surface: `#2d2f37`
- Primary accent (Ant blue): `#1668dc`
- Borders: `rgba(255, 255, 255, .06–.12)`
- Typography: **system font stack only** (no external webfonts).
- Keep all UI text in English.
