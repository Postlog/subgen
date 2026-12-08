# Design

## Context

Mobile Mihomo clients freeze the host app UI while the VPN tunnel runs in a background network extension, so `Profile-Update-Interval` does not refresh inline `rules:` while connected. By contrast, the Mihomo core itself refreshes `rule-providers` on their `interval` while the tunnel is up. External upstream lists already use `rule-providers` (with optional mirroring), whereas operator-authored rules previously had to be inlined in `rules:` or hosted externally.

## Decision

Introduce a typed `RuleProviderSource` (`external` | `authored`) on `mihomo_rule_providers` plus a recursive `mihomo_authored_matchers` table (migration `0021`). Authored providers store target-less matcher trees (leaf matchers with optional `no-resolve` on IP types at any depth, plus recursive `AND`/`OR`/`NOT`; never `MATCH` or `RULE-SET`), force `behavior: classical` and `format: text`, carry no upstream URL or mirror entry, and render to `<publicBase>/sub/mihomo/<token>/rules/<name>` with a SHA-256-hashed local `path:` to avoid cross-profile cache collisions.

`GET /sub/{kind}/{token}/rules/{name}` resolves the indexed subscription token directly to the user and effective config (`custom` else `base`) in SQLite without calling the fleet service or 3x-ui panels, and returns the rendered classical lines with `X-Content-Type-Options: nosniff`. Binding the URL to `{token}` keeps authored lists private and transparently switches a connected client between base and custom configs when custom ownership changes. The admin modal provides both a visual recursive matcher builder and a bulk line importer that parses classical lines and bare values into structured matchers, and block clipboard operations deep-copy authored matcher trees across config scopes.
