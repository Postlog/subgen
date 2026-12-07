# Admin Users Spec

## Purpose

The admin-facing management of subscription users: listing with filters and pagination,
creating, editing, deleting, and recreating users, plus exposing each user's ready-to-use
subscription links. Value validation lives in the service and surfaces as typed `4xx`
responses; uniqueness conflicts surface as `409`. This capability owns the HTTP contract;
the cross-panel client lifecycle it triggers is specified in `user-provisioning`.
## Requirements
### Requirement: List users with filters and pagination

`GET /admin/api/users` SHALL return a page of users with their connections and subscription
links, and MUST clamp pagination to safe bounds.

#### Scenario: Default page

- **WHEN** `GET /admin/api/users` is called without pagination parameters
- **THEN** the response is `200` with `{ users, total, page, perPage }`
- **AND** `page` defaults to 1 and `perPage` defaults to 50

#### Scenario: Pagination clamping

- **WHEN** `perPage` is greater than 200, or `page`/`perPage` is below 1
- **THEN** `perPage` is clamped to at most 200, `page` below 1 becomes 1, and `perPage` below 1 becomes 50

#### Scenario: Text filter

- **WHEN** the `q` query parameter is provided
- **THEN** only users whose name matches the substring are returned

#### Scenario: Inbound filter is OR-matched

- **WHEN** the `inbound` parameter lists one or more inbound ids
- **THEN** a user is included if it is bound to at least one of those inbounds

#### Scenario: Each user carries connections and links

- **WHEN** a user is returned
- **THEN** it includes its `inbounds` (each with `id`, `label`, and `port`)
- **AND** it includes a `sub.links` array; the separate live endpoint returns traffic and missing inbound IDs for the displayed users

### Requirement: Create user

`POST /admin/api/users/create` SHALL create a user from a name, an optional description, and a
set of inbound ids, validating the input in the service and mapping each domain error to a typed
`4xx`.

#### Scenario: Successful creation

- **WHEN** a valid name, optional description, and at least one existing inbound id are submitted
- **THEN** the response is `200` with a success message
- **AND** the user is provisioned across the selected inbounds' panels

#### Scenario: Invalid name

- **WHEN** the name does not match the allowed format (lowercase letters, digits, `_`, `-`, 1–32 chars)
- **THEN** the response is `400` reporting an invalid name (`entity.ErrInvalidUserName`)

#### Scenario: No connection selected

- **WHEN** the inbound id list is empty
- **THEN** the response is `400` reporting that at least one connection is required (`entity.ErrNoConnectionSelected`)

#### Scenario: Description too long

- **WHEN** the description exceeds 500 characters
- **THEN** the response is `400` reporting the description is too long (`entity.ErrDescriptionTooLong`)

#### Scenario: Unknown inbound or node

- **WHEN** an inbound id (or its node) does not exist
- **THEN** the response is `400` reporting the missing inbound/node (`entity.ErrInboundNotFound` / `entity.ErrNodeNotFound`)

#### Scenario: Name already taken

- **WHEN** the name collides with an existing user
- **THEN** the response is `409` reporting the name is taken (`entity.ErrNameTaken`)

#### Scenario: Email already present on a panel

- **WHEN** a panel already holds a client with the same email (nickname)
- **THEN** the response is `409` reporting the panel collision (`entity.PanelClientExistsError`, naming the node)

### Requirement: Edit user

`POST /admin/api/users/edit` SHALL replace a user's inbound set and description, applying the
same validation as creation and re-binding the user across panels.

#### Scenario: Successful edit

- **WHEN** an existing user id, a non-empty set of existing inbound ids, and an optional description are submitted
- **THEN** the response is `200` with a success message
- **AND** the user's connections and description are updated and panels re-bound

#### Scenario: Edit validation mirrors create

- **WHEN** the new inbound set is empty, the description is too long, or an inbound does not exist
- **THEN** the response is `400` with the corresponding validation error

### Requirement: Delete user

`POST /admin/api/users/delete` SHALL remove a user and best-effort remove its panel clients.

#### Scenario: Successful deletion

- **WHEN** an existing user id is submitted
- **THEN** the response is `200` with a success message
- **AND** the user's clients are removed from its panels where reachable, and the user row is deleted

### Requirement: Recreate user clients

`POST /admin/api/users/recreate` SHALL re-provision a user's panel clients from the stored
connections, to repair drift.

#### Scenario: Successful recreate

- **WHEN** an existing user id is submitted
- **THEN** the response is `200` with a success message
- **AND** the user's clients are re-bound on all its panels from the stored connection set

### Requirement: Subscription links are backend-owned

Each user's `sub.links` SHALL be produced by the backend link catalog as ordered
`{ title, value }` pairs, so the frontend renders them verbatim without hardcoding any link.

#### Scenario: Links rendered from the catalog

- **WHEN** a user is listed
- **THEN** `sub.links` contains one entry per catalog link, each with a `title` and a `value` URL/deeplink
- **AND** the titles and formats come from the backend, not the client

### Requirement: Progressive user directory

The Users page SHALL display stored users before loading live traffic, poll panels concurrently with a three-second deadline and identify unreachable nodes.

#### Scenario: One panel times out

- **WHEN** a panel times out and another panel reports traffic
- **THEN** the directory remains visible and the row displays available traffic marked partial for a user bound to both panels

#### Scenario: A client is missing

- **WHEN** a responding panel has no client for the selected connection
- **THEN** the row and user editor explain in text that the inbound is assigned in Subgen and the panel has no client for it

#### Scenario: Confirm deletion

- **WHEN** the operator opens the user deletion dialog
- **THEN** deletion requires entering the exact username

### Requirement: Bounded panel observations for directory navigation

The Users page SHALL revalidate directory assignments on navigation. All readers SHALL share a complete panel observation for up to 15 seconds or a partial one for up to three seconds. The first read after expiry or explicit invalidation SHALL start a new poll. Concurrent readers SHALL share that poll.

#### Scenario: A client is removed directly in 3x-ui

- **WHEN** a panel client is removed outside subgen after a complete observation
- **THEN** the next Users read after the 15-second window reports the missing binding if the panel is reachable

#### Scenario: Return after a panel write

- **WHEN** an administrator returns to Users after a user write that attempted to change a panel
- **THEN** the directory reads current assignments and its panel observation is refreshed

### Requirement: Inspect subscription clients

The subscription dialog SHALL open on Links. Its Info tab SHALL show the effective All or Custom profile, its revision, and each observed user agent and hardware ID pair with its delivered revision, freshness, and fetch time. Freshness SHALL compare the client's recorded delivery digest against the user's current locally rendered subscription (falling back to config identity and revision for pre-digest rows or legacy panel-dependent bindings).

#### Scenario: Inspect a subscription

- **WHEN** an administrator opens Info in the Subscription column
- **THEN** the directory shows "No fetches yet" below Info for an empty history, the outdated count when any client is behind, and only the button when all observed clients are current
- **AND** Links is selected and offers the user's copyable links
- **AND** selecting Info shows the observed clients, or an empty state, with a toggle for raw user agents
- **AND** deleting the user removes their stored observations

#### Scenario: Rendered subscription changes without a config editor revision bump

- **WHEN** a user's assigned inbounds, credentials, inbound proxy settings, or node VPN host change while the Mihomo Config revision stays the same
- **THEN** observed clients whose recorded delivery digest differs from the current rendered subscription are counted as outdated in the directory
- **AND** Info labels those clients as outdated with a YAML-changed indicator alongside their delivered revision until they re-fetch
- **AND** edits that do not change the rendered subscription (such as a panel token or admin description) keep clients current

#### Scenario: Delete client records from Info

- **WHEN** an administrator deletes one record or confirms clearing all records for the selected user
- **THEN** the client list and directory count reflect the remaining Mihomo observations
- **AND** a later fetch with a deleted pair records it again

#### Scenario: Inspect the selected config

- **WHEN** the administrator opens, switches or saves a profile in Mihomo Config
- **THEN** the Config heading shows the saved revision of the selected profile as vN

### Requirement: Name subscription devices

Administrators SHALL be able to assign, edit and forget a plain-text display name for a user's reported, non-empty HWID in Info. The name SHALL apply to every observation of the same HWID for that user. The raw HWID and each observation's delivered revision and fetch time SHALL remain available.

#### Scenario: Name an observed device

- **WHEN** an administrator saves a name on one of two UA rows with the same HWID for one user
- **THEN** both rows show the saved name and their original HWID
- **AND** a different user reporting the same HWID keeps their own label
- **AND** observations with an absent HWID offer no naming action

#### Scenario: Manage a name after history removal

- **WHEN** manual deletion, clearing or retention removes the last observation for a named device
- **THEN** the saved mapping survives the removal
- **AND** when the device returns, its name can be edited directly in the Device cell

#### Scenario: Bound storage attributable to downloads

- **WHEN** a client repeatedly supplies previously unseen hardware IDs
- **THEN** these requests create no saved device names
- **AND** the existing observation limit still applies

#### Scenario: Forget a name

- **WHEN** an administrator selects Remove in the editor or saves a blank name
- **THEN** all affected observations show their raw HWID and retain their fetch history
- **AND** deleting the subscription owner removes all of that owner's saved names
