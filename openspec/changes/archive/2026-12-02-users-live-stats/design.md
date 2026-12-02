## Decision

Serve the SQLite directory at GET /admin/api/users. Fetch panel observations for the displayed IDs at GET /admin/api/users/live. Show the empty state only after the directory responds. Reuse the nodes request across tabs and invalidate it after node mutations. Join responses by user and inbound IDs. A three-second context per panel bounds the wait while successful observations remain available. Distinguish an unreachable panel from a missing client on a responding panel.
