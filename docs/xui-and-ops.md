# 3x-ui API Compatibility, Dev Gotchas, and Deploy

Operational and external-API facts that `subgen`'s code and operator workflows depend on. Full system design lives in [`docs/subgen.md`](subgen.md).

## 3x-ui API compatibility

- Production panel access goes through `internal/service/xuipanel`. Its registry selects the API flavor for each panel; HTTP methods and private wire DTOs live in `internal/clients/xui`. See [Panel API compatibility](subgen.md#panel-api-compatibility).
- **Auth = Bearer API token.** Send `Authorization: Bearer <token>` (issue via `x-ui setting -getApiToken` or Settings -> API tokens in the panel). Token calls bypass CSRF and do not need cookie login. (Browser login on 3.x requires `<meta name="csrf-token">` -> `X-CSRF-Token`, which `subgen` does not use.)
- **Client management endpoints:** `/panel/api/clients/*` (`add`, `update/:email`, `del/:email`, plus attachment removal). The legacy `/panel/api/inbounds/addClient` returns `404` on 3.2.x.
- **`add` payload gotcha:** `{"client":{...,"tgId":0},"inboundIds":[...]}` — `tgId` MUST be an integer (`0`), not a string, otherwise the panel returns `400`.
- **JSON object vs JSON string payloads:** `settings` and `streamSettings` arrive as JSON objects on 3.x (and as JSON-encoded strings inside JSON on older versions). Parse both via `json.RawMessage`.
- **Inbound tag convention:** `in-<port>-<net>` (for example, `in-8443-tcp`).

### Client identity model

A 3x-ui client is one `uuid` (VLESS credential); `email` and `subId` are labels on that `uuid`. **One client can attach to many inbounds** by passing multiple IDs in `inboundIds`, sharing the same `uuid`, `email`, and `subId`.

Known 3x-ui pitfalls:
- `del/:email` resolves `email` -> one `uuid` and deletes it across inbounds. If the same `email` exists on two inbounds with **different** `uuid`s (provisioned via separate `add` calls), deletion fails with `Client Not Found In Inbound For ID: <uuid>` and deletes nothing.
- `subId` is unique per `email`; reusing a `subId` across two emails fails with `subId already in use`.

Therefore, `subgen` provisions each user as **one client per panel** (one `uuid`, `email = nickname`, shared `subId`), attached to all selected inbounds in a single `add`. Edits re-bind the same client while preserving its `uuid`.

## Dev gotchas (operator Mac)

- **No `sqlite3` binary on VPN nodes.** To inspect `/etc/x-ui/x-ui.db`, copy it locally or query through the 3x-ui HTTP API.
- **Local HTTP(S) proxy kills non-standard ports** (for example `61001`). Prefix manual `curl` or `go` commands targeting panels with:
  ```sh
  env -u HTTPS_PROXY -u https_proxy -u HTTP_PROXY -u http_proxy <cmd>
  ```
  `subgen` itself is unaffected because its HTTP transport does not use proxy env vars.
- **Production safety:** Prod nodes are live and shared with real users. Always perform read-only recon first, and confirm any externally visible or irreversible action (deploy, Xray restart, client/config mutations).

## Deploy

- **Runtime:** Docker Compose (no systemd, no SIGHUP reload — config flows bottom-up from SQLite on every request).
- **Production deploy:** Manual GitHub Actions workflow (`.github/workflows/deploy.yml`, `workflow_dispatch`). The image builds on the CI runner (the node is RAM-constrained), ships over SSH (`docker save | ssh | docker load`), renders `.env` from `production` Environment secrets, and runs `docker compose up -d`.
- **Startup migrations:** A one-shot Compose service runs `cmd/migrate` (`migrations.Apply`) before the API server and scheduled cron jobs start.
- **TLS cert reload:** Managed by `internal/cert`.
