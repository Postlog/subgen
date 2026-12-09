# 3x-ui API Quirks & Local Troubleshooting

External-API behavior and local development gotchas that `subgen` depends on. For full system architecture see [`docs/subgen.md`](subgen.md); for production setup see [`docs/deployment.md`](deployment.md).

## 3x-ui API compatibility

- All panel calls go through `internal/service/xuipanel`, which selects the API variant per detected [`MHSanaei/3x-ui`](https://github.com/MHSanaei/3x-ui) version (`>= 3.1.0`). Low-level HTTP methods and private wire DTOs live in `internal/clients/xui`. See [Panel API compatibility](subgen.md#panel-api-compatibility).
- **Auth = Bearer API token:** Send `Authorization: Bearer <token>` (issue via `x-ui setting -getApiToken` or *Settings → API tokens* in the panel). Bearer calls bypass CSRF and do not use cookie login.
- **Client management endpoints:** `/panel/api/clients/*` (`add`, `get/:email`, `del/:email`, `bulkCreate`, `bulkAttach`). The legacy `/panel/api/inbounds/addClient` endpoint returns `404` on 3.2.x.
- **`add` payload gotcha:** `{"client":{...,"tgId":0},"inboundIds":[...]}` — `tgId` MUST be an integer (`0`), not a string, otherwise the panel returns `400`.
- **JSON object vs JSON string payloads:** `settings` and `streamSettings` arrive as JSON objects on 3.x (and as JSON-encoded strings inside JSON on older versions). Parse both via `json.RawMessage`.
- **Inbound tag convention:** `in-<port>-<net>` (for example, `in-8443-tcp`).

### Client identity model

A 3x-ui client is one `uuid` (VLESS credential); `email` and `subId` are labels on that `uuid`. **One client can attach to many inbounds** by passing multiple IDs in `inboundIds`, sharing the same `uuid`, `email`, and `subId`.

Known 3x-ui pitfalls:
- `del/:email` resolves `email` → one `uuid` and deletes it across inbounds. If the same `email` exists on two inbounds with **different** `uuid`s (provisioned via separate `add` calls), deletion fails with `Client Not Found In Inbound For ID: <uuid>` and deletes nothing.
- `subId` is unique per `email`; reusing a `subId` across two emails fails with `subId already in use`.

Therefore, `subgen` provisions each user as **one client per panel** (one `uuid`, `email = nickname`, shared `subId`), attached to all selected inbounds in a single call. Edits re-bind the same client while preserving its `uuid`.

## Local development & troubleshooting

- **Local HTTP(S) proxy env vars on non-standard panel ports:** If your workstation exports `HTTP_PROXY` / `HTTPS_PROXY`, manual `curl` or `go` commands targeting 3x-ui panels on custom ports may be blocked by your local proxy. Clear them when debugging manually:
  ```sh
  env -u HTTPS_PROXY -u https_proxy -u HTTP_PROXY -u http_proxy curl ...
  ```
  `subgen` itself is unaffected unless you explicitly bind an outbound proxy to a node in the admin UI.
- **Live frontend reload:** Set `SUBGEN_STATIC_DIR=internal/handlers/web/static` in `.env` so edits to `app.js`, `config-editor.js`, `app.css`, and `index.html` appear on a plain browser reload without rebuilding Go.
- **Black-box API tests against real 3x-ui:** Run `make apitest` (or `make -C apitest test`) to spin up isolated `3x-ui` containers in Docker and exercise user, node, subscription, and MCP suites safely with zero impact on live panels. See [`apitest/README.md`](../apitest/README.md).
