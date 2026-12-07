## ADDED Requirements

### Requirement: Name subscription devices

Administrators SHALL be able to assign, edit and forget a plain-text display name for a user's reported, non-empty HWID in Info. The name SHALL apply to every observation of the same HWID for that user. The raw HWID and each observation's delivered revision and fetch time SHALL remain available.

#### Scenario: Name an observed device

- **WHEN** an administrator saves a name on one of two UA rows with the same HWID for one user
- **THEN** both rows show the saved name and their original HWID
- **AND** a different user reporting the same HWID keeps their own label
- **AND** observations with an absent HWID offer no naming action

#### Scenario: Manage a name after history removal

- **WHEN** manual deletion, clearing or retention removes the last observation for a named device
- **THEN** its name remains editable and removable in the user's saved names
- **AND** if the device returns, its saved name appears in Info

#### Scenario: Bound storage attributable to downloads

- **WHEN** a client repeatedly supplies previously unseen hardware IDs
- **THEN** these requests create no saved device names
- **AND** the existing observation limit still applies

#### Scenario: Forget a name

- **WHEN** an administrator selects Remove in the editor, saves a blank name, or forgets a saved name
- **THEN** all affected observations show their raw HWID and retain their fetch history
- **AND** deleting the subscription owner removes all of that owner's saved names
