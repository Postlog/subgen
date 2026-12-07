## ADDED Requirements

### Requirement: Inspect subscription clients

The admin user editor SHALL show each distinct pair of user agent and hardware ID from the same subscription request, with a readable client label and access to the original UA string.

#### Scenario: Open user details

- **WHEN** an authenticated administrator opens an existing user's details
- **THEN** the editor shows a row for each pair, a dash for a missing header, and an empty state when there are no observations
- **AND** the stored observations are removed when the user is deleted

#### Scenario: Find clients pending a profile update

- **WHEN** the administrator filters the directory for pending updates
- **THEN** the filtered total and page include users with an outdated observed client or no observed download
- **AND** the directory shows the current and total client counts and the editor shows the target revision, last delivered revision and fetch time per pair
