## ADDED Requirements

### Requirement: Record subscription client headers

Subgen SHALL record distinct User-Agent and X-HWID pairs for the resolved owner of a successfully rendered subscription. The generated Clash Mi installation link SHALL include `xhwid=true`.

#### Scenario: Repeated refreshes with optional headers

- **WHEN** a client fetches the same subscription repeatedly and supplies either or both headers
- **THEN** each distinct pair is retained once for that user, with an empty value for an absent header; requests with both headers absent share one anonymous pair
- **AND** a failure to record observations still allows the rendered profile to be served

#### Scenario: A new pair exceeds the history limit

- **WHEN** adding a pair would exceed 32 distinct pairs for one user and engine
- **THEN** the insertion and eviction of the least recently fetched pairs commit together
- **AND** fetching an existing pair refreshes its revision and time without consuming a slot

#### Scenario: An editor revision is served

- **WHEN** a client fetches its effective profile
- **THEN** its observation records the served config identity, revision and fetch time
- **AND** a concurrent save cannot acknowledge an unseen revision

#### Scenario: Save or clone a profile

- **WHEN** a different decoded draft is saved
- **THEN** the profile revision advances atomically with the save
- **AND** repeating the same save keeps its revision, and editing a base leaves existing personal revisions independent
