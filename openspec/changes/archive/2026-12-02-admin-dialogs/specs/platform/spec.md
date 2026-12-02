## ADDED Requirements

### Requirement: Accessible admin dialogs

Admin dialogs SHALL expose a title and keyboard-accessible controls and keep actions available when their content scrolls.

#### Scenario: Keyboard dismissal

- **WHEN** an operator opens a dialog and uses Tab or Shift+Tab
- **THEN** keyboard focus stays in the dialog
- **WHEN** the operator presses Escape
- **THEN** the dialog closes and focus returns to its opener if still available

#### Scenario: Edit node credentials

- **WHEN** an operator edits an existing Hysteria2 inbound
- **THEN** each protocol setting has a visible label and stored passwords appear as empty inputs with the API token's dot placeholder

#### Scenario: Add inbounds to the node editor

- **WHEN** an operator adds inbound rows to the open node editor
- **THEN** the dialog keeps its initial viewport-bounded height and excess content scrolls inside its body
