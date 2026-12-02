# Config block editing

## Context

Each personal config is independent. Group and provider identifiers in one draft cannot be reused directly in another.

## Decision

Use a versioned text clipboard payload carrying the selected rows and their dependencies. Resolve references in the destination draft and prompt before adding missing dependencies. Track selection per section so one paste can target a single section or several. Keep drafts and undo history in the editor while switching scopes. Text fields and the YAML editor retain their native shortcuts.

## Alternatives

Dragging rows across scopes would require both configs to be open at once. A server-side copy operation would persist changes before the operator could review them alongside other edits.

## Consequences

The existing save endpoint remains the persistence boundary. Clipboard transfers are scoped to one Subgen origin, and unsaved drafts last for the current page session.
