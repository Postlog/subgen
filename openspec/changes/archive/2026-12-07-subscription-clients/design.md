# Design

Store each distinct pair of header values under its subscription owner in SQLite. A unique key on owner, User-Agent and X-HWID makes concurrent downloads idempotent. UA and hardware ID can each be present independently. User deletion cascades to these records.

Capture the optional headers after rendering succeeds. Recording failures are logged and the rendered subscription is still returned. Only the authenticated details endpoint reads these values. Formatting at read time preserves the original UA for inspection and allows updated recognition of clients.

A per-request event log would store every refresh without adding information to the requested list of pairs. Tracking at the proxy layer would describe a different event. The records describe subscription downloads and contain client-supplied values.
