# Tasks

- [x] Add `delivered_digest BLOB` migration for `subscription_clients` and persist it on subscription fetches with pre-read `fetched_at` timestamps.
- [x] Add `render.Prepared`, `RenderWithDigest`, `DeliveryDigest`, and `OptionsFromProfile` in `internal/mihomo/render`.
- [x] Add batched delivery, local inbound, and config-profile repository reads and scope `mihomo_proxy_group_members` reads by `config_id`.
- [x] Implement `internal/service/substatus` and wire `users_get` and `user_subscription_clients`.
- [x] Expose `contentChanged` in `user_subscription_clients` and display `(outdated · YAML changed)` in the admin UI.
- [x] Cover unit, repository integration, and API tests plus update OpenSpec specs and `CHANGELOG.md`.
