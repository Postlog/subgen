## 1. Storage and ownership

- [x] 1.1 Add the forward migration for the user-owned name mapping and implement scoped lookup, save, list and removal.
- [x] 1.2 Cover repeated names, two UAs with one ID, different users with the same ID, empty IDs, concurrent observation eviction, history clearing and user deletion in SQLite tests.

## 2. Admin API

- [x] 2.1 Return the optional device name with each observed pair and add authenticated operations to save, page through and forget names. Regenerate ogen and implement each operation with its tests.
- [x] 2.2 Cover Unicode input, owner isolation, name removal, preserved revisions, returning devices and the absence of mapping writes during public downloads.

## 3. Subscription dialog

- [x] 3.1 Add inline naming to the Device cell, preserve the raw ID and update matching rows after a successful edit.
- [x] 3.2 Add the collapsed Saved names list and clarify the existing bulk history deletion confirmation.
- [x] 3.3 Verify keyboard, mobile and desktop behavior, failed saves and editing with an empty fetch history.
- [x] 3.4 Update the PR's changelog entry, validate specs, run make all and archive this change upon implementation.
