# Mihomo Config Spec

## Purpose

The routing configuration domain for the mihomo engine: proxy groups, routing rules (including
recursive logical rules), rule providers, a base YAML preamble, and profile metadata. The model
is strongly typed — routing targets and group members are a single typed `PolicyRef`
(`direct`/`reject`/…/`inbound`/`group`), never a magic string. The config is decoded and
validated in `internal/mihomo` with sentinel errors; the admin handler maps each sentinel to a
typed `400` with a local message. Group references cross the HTTP boundary by array index, not
database id. The admin endpoints read, save, list, create, and delete configs, and probe a rule
provider.
## Requirements
### Requirement: Typed policy references and catalogs

The config model SHALL resolve routing targets and group members through a typed `PolicyRef`
(kind plus optional inbound/group id) and MUST expose the reference taxonomy via a schema
endpoint so the frontend hardcodes nothing.

#### Scenario: Schema catalog served

- **WHEN** `GET /admin/api/config/mihomo/schema` is called
- **THEN** the response is `200` describing `actions`, `ruleProvider` behaviors/formats, `proxyGroup` types (with allowed member categories), `rules` types (with allowed destination categories and per-type flags), and `generatedKeys`
- **AND** option lists are sorted by name

#### Scenario: Exactly one reference mode per PolicyRef

- **WHEN** a `PolicyRef` is validated
- **THEN** a built-in kind carries no inbound/group id, an inbound kind carries only an inbound id, and a group kind carries only a group index

### Requirement: Read effective config

`GET /admin/api/config/mihomo` SHALL return the base config when no user scope is given, the
user's custom config when `?user=<id>` is given, and `404` when that user has no custom config.

#### Scenario: Read base

- **WHEN** `GET /admin/api/config/mihomo` is called without `user`
- **THEN** the response is `200` with the base config (an empty config if none was ever saved)

#### Scenario: Read existing custom

- **WHEN** `GET /admin/api/config/mihomo?user=<id>` is called for a user that has a custom config
- **THEN** the response is `200` with that user's custom config

#### Scenario: Read missing custom

- **WHEN** `GET /admin/api/config/mihomo?user=<id>` is called for a user with no custom config
- **THEN** the response is `404`

### Requirement: Save config with full validation

`POST /admin/api/config/mihomo/save` SHALL decode and validate the whole config and persist it
atomically, mapping any validation failure to a `400` with a specific message; an absent `userId`
targets the base config and a positive `userId` targets that user's custom config.

#### Scenario: Save base

- **WHEN** a valid config is posted with no `userId`
- **THEN** the response is `200` and the base config is replaced atomically

#### Scenario: Save custom requires an existing custom

- **WHEN** a config is posted with a positive `userId` for a user that has no custom config
- **THEN** the response is `400` reporting the user has no custom config (`entity.ErrUserConfigNotFound`)

#### Scenario: Proxy-group validation

- **WHEN** a group has an empty or duplicate name, an unknown type, no members, a field not allowed for its type, or the groups form a cycle
- **THEN** the response is `400` reporting that specific group error

#### Scenario: Routing-rule validation

- **WHEN** a rule has an unknown type, a `MATCH` nested inside a logical rule, a missing value where required (or a value where not allowed), `no-resolve` on an unsupported type, an out-of-range provider reference, a top-level rule without a target, or a nested rule that carries a target
- **THEN** the response is `400` reporting that specific rule error

#### Scenario: Logical-rule arity

- **WHEN** a `NOT` rule does not have exactly one child, or an `AND`/`OR` rule has fewer than two children
- **THEN** the response is `400` reporting the arity error

#### Scenario: Rule-provider validation

- **WHEN** a provider has an empty name or URL, an unknown behavior, or an unknown format
- **THEN** the response is `400` reporting that specific provider error

#### Scenario: Duplicate provider name

- **WHEN** two providers in the config share a name
- **THEN** the save fails `400` reporting the provider name is taken (`entity.ErrRuleProviderNameTaken`, from the database constraint)

#### Scenario: Base YAML guard

- **WHEN** the base YAML does not parse, or contains a generated key (`proxies`, `proxy-groups`, `proxy-providers`, `rules`, `rule-providers`, `sub-rules`)
- **THEN** the response is `400` reporting the invalid YAML or the generated key

#### Scenario: Profile validation

- **WHEN** the profile title or filename is empty, the filename contains `/`, `\`, or control characters, the update interval is not a positive number, or the nodes refresh interval (`proxiesInterval`) is not a positive number of seconds
- **THEN** the response is `400` reporting that specific profile error

### Requirement: List custom configs

`GET /admin/api/config/mihomo/customs` SHALL return the set of users that have a custom config
alongside the full user list, so the admin can scope edits.

#### Scenario: Customs and users returned

- **WHEN** `GET /admin/api/config/mihomo/customs` is called
- **THEN** the response is `200` with `{ customs, users }`, where `customs` is a subset of `users`

### Requirement: Create custom config by cloning the base

`POST /admin/api/config/mihomo/custom/create` SHALL create a user's custom config as an
independent clone of the base, refusing if one already exists.

#### Scenario: Clone created

- **WHEN** a `userId` with no existing custom config is posted
- **THEN** the response is `200` and a custom config is created from a snapshot of the base

#### Scenario: Custom already exists

- **WHEN** a `userId` that already has a custom config is posted
- **THEN** the response is `400` reporting the custom already exists (`entity.ErrUserConfigExists`)

### Requirement: Delete custom config

`POST /admin/api/config/mihomo/custom/delete` SHALL delete a user's custom config (reverting them
to the base), refusing if none exists.

#### Scenario: Custom deleted

- **WHEN** a `userId` that has a custom config is posted
- **THEN** the response is `200` and the custom config is removed

#### Scenario: No custom to delete

- **WHEN** a `userId` with no custom config is posted
- **THEN** the response is `400` reporting the user has no custom config (`entity.ErrUserConfigNotFound`)

### Requirement: Probe a rule provider

`POST /admin/api/config/mihomo/provider/check` SHALL fetch a provider URL read-only and report a
typed outcome without persisting anything.

#### Scenario: Reachable and matching

- **WHEN** the URL returns `200` with content matching the declared format
- **THEN** the response is `200` describing the format and size

#### Scenario: Unreachable, HTTP error, empty, or format mismatch

- **WHEN** the URL cannot be reached, returns a non-`200` status, returns an empty body, or returns content not matching the declared format
- **THEN** the response is `400` reporting that specific outcome

### Requirement: Config-scoped subscription names

The editor and subscription SHALL resolve an inbound by its override in the active config, falling back to its fleet name when no override exists.

#### Scenario: Personal names

- **WHEN** a personal config is cloned and its inbound alias is changed
- **THEN** the user's proxy declaration, routing targets and group members use that name and the base config retains its own mapping

#### Scenario: Unassigned inbound

- **WHEN** the operator edits a personal config
- **THEN** unassigned inbounds remain visible as unavailable options in group and rule selectors and existing references are preserved

#### Scenario: Assigned aliases and alphabetical lists

- **WHEN** an operator edits aliases in a personal config
- **THEN** the table shows only assigned inbounds sorted by Subgen name and saving preserves existing overrides for hidden inbounds
- **AND** the base alias table lists all inbounds and policy pickers sort by displayed name

#### Scenario: An alias is reused

- **WHEN** two configs use the same subscription name
- **THEN** each config can be saved independently
- **AND** a name collision inside one config identifies the conflicting name and whether it is used by another inbound, a proxy group or a built-in action

### Requirement: Insert editable items at the top

The editor SHALL prepend new rules, nested conditions, groups, members and providers so the operator can immediately drag them into place.

#### Scenario: Prepend and reorder

- **WHEN** an operator adds a provider, moves it and saves
- **THEN** its position survives reopening the editor and references to other providers still resolve correctly

### Requirement: Edit structured blocks across config scopes

The Mihomo editor SHALL support selection, copy, paste, confirmed deletion and undo for inbound aliases, profile fields, proxy groups, rules and rule providers. Changes SHALL stay in the target draft until the operator saves it.

#### Scenario: Select across sections

- **WHEN** the operator invokes Select all outside a text editor
- **THEN** the editor selects rows in the active sections, or in all five structured sections if none is active
- **AND** Escape or a click between sections clears selection

#### Scenario: Paste rules into a personal config

- **WHEN** the operator pastes copied blocks with selection active in Rules
- **THEN** the editor pastes the rules and reuses referenced groups and providers by name where possible
- **AND** if dependencies must be added, a dialog lists them and accepts Enter to proceed or Escape to cancel the entire paste

#### Scenario: Delete selected blocks

- **WHEN** the operator presses Delete with rows selected
- **THEN** Escape cancels and preserves the selection, and Enter confirms while keeping selection mode active
- **AND** undo can restore the deleted rows before saving

### Requirement: Generate UDP rejection rules

The rules editor SHALL expose one opt-in setting per config. It defaults to off and is copied into newly cloned configurations.

#### Scenario: Generate UDP rejection rules

- **WHEN** saving a guarded config (`blockUnsupportedUDP: true`) containing non-last `MATCH` rules or a rule targeting a group with a reachable `PASS` member
- **THEN** the API accepts and persists the config without rejecting `PASS` groups, and the renderer skips generated UDP rejection rules solely on those `PASS`-reachable targets.

### Requirement: Author nested matcher options

The rule catalog SHALL offer `PROCESS-PATH-REGEX` as a value-taking matcher. The editor SHALL offer `no-resolve` for supported matchers at any depth, and the config API SHALL preserve the flag on save and read.

#### Scenario: IP rule-set option inside a logical rule

- **WHEN** an operator enables `no-resolve` on a `RULE-SET` child of an `OR` and saves the config
- **THEN** reading the config returns the flag on that child

### Requirement: Proxy group member aliases

A profile SHALL support optional aliases on proxy group members. A resolved alias SHALL appear in the parent and identify a hidden single-member select pointing to the original target.

#### Scenario: Aliased member

- **WHEN** a subscriber has access to a member with an alias
- **THEN** the alias occupies the original position and routes through the resolved member

#### Scenario: Filtered member

- **WHEN** a subscriber lacks the referenced inbound
- **THEN** both the member and its hidden selector are omitted

### Requirement: Rule-provider source (external or authored)

A rule-provider SHALL carry a typed `source`: `external` (an upstream URL, optionally mirrored) or `authored` (an operator-edited matcher list served by Subgen as classical text). An `external` provider requires a non-empty URL, known behavior, and known format. An `authored` provider MUST carry no URL and at least one valid target-less matcher (leaf matchers with optional `no-resolve` on IP types at any depth, or recursive `AND`/`OR`/`NOT` conditions, and never `MATCH` or `RULE-SET`). Cloning or copying a provider across config scopes SHALL preserve its source and matcher tree.

#### Scenario: Valid authored provider

- **WHEN** a provider with `source: authored`, no URL, and a non-empty tree of valid target-less matchers is saved
- **THEN** the response is `200` and the provider is persisted with `behavior: classical`, `format: text`, and its matcher tree

#### Scenario: Invalid authored provider

- **WHEN** an authored provider sets a URL, carries no matchers, includes `MATCH` or `RULE-SET`, sets a target, or sets `no-resolve` on an unsupported matcher
- **THEN** the response is `400` reporting that specific validation error

### Requirement: Ordered proxy-group live-delivery validation

In ordered proxy-groups (`select`, `fallback`, `relay`), every static-only member that Mihomo cannot load from a `proxy-provider` (nested `group`, `PASS`, `REJECT-DROP`, `REJECT-NO-DROP`) MUST appear before all `inbound` members. `DIRECT` and `REJECT` MAY appear in any position because they are delivered natively inside the group's live `proxy-provider`. Both the admin schema (`preservesOrder` on group types, `canLiveInProvider` on actions) and MCP schema SHALL advertise these capabilities so editors surface live validation errors while editing, and config validation/save endpoints SHALL reject violating groups with `400` (`ErrGroupInboundBeforeStatic`).

#### Scenario: Reject inbound before nested group in ordered group

- **WHEN** an operator saves or validates a `select`, `fallback`, or `relay` group placing an `inbound` before a nested `group`, `PASS`, `REJECT-DROP`, or `REJECT-NO-DROP`
- **THEN** validation fails with `ErrGroupInboundBeforeStatic` (HTTP `400` / MCP `validation_error`) and the admin editor displays an inline validation error while editing

#### Scenario: Allow inbound before DIRECT or REJECT in ordered group

- **WHEN** an operator saves a `select` or `fallback` group placing inbounds before `DIRECT` or `REJECT` (with or without member aliases)
- **THEN** validation succeeds and the group is served fully live via `use: [group-<name>]` without wrapper groups
