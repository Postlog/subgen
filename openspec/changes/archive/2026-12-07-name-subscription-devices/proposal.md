## Why

An administrator checking an outdated subscription often sees several similar UA strings and opaque hardware IDs. A device name should still identify the same user's phone after a client upgrade or a history cleanup.

## What Changes

- Name a reported X-HWID directly in the subscription Info tab. Show the name on every observation for that user's HWID and keep the original ID available.
- Keep names after their last observation disappears. Allow renaming or removing a label in the Device cell when the device is visible.
- Store only names explicitly saved by an administrator. Keep the existing 32-pair history policy independent of those names.

## Capabilities

### Modified Capabilities

- `admin-users` gains device naming and management in the subscription dialog.

## Impact

A new SQLite migration adds user-owned device names. The authenticated admin API, users repository and Vue subscription dialog gain name lookup and editing. The public subscription request path and generated subscription contents require no changes.
