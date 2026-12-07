## ADDED Requirements

### Requirement: Record subscription client headers

Subgen SHALL record distinct User-Agent and X-HWID pairs for the resolved owner of a successfully rendered subscription. The generated Clash Mi installation link SHALL include `xhwid=true`.

#### Scenario: Repeated refreshes with optional headers

- **WHEN** a client fetches the same subscription repeatedly and supplies either or both headers
- **THEN** each distinct pair is retained once for that user, with an empty value for an absent header; requests with both headers absent add no entry
- **AND** a failure to record observations still allows the rendered profile to be served
