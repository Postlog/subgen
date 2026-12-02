## ADDED Requirements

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
