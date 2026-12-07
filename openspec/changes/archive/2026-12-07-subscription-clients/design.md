# Design

Store each distinct pair of header values under its subscription owner in SQLite. A unique key on owner, engine, User-Agent and X-HWID makes concurrent downloads idempotent. Requests with missing headers share the corresponding empty component of the key. User deletion cascades to these records.

Capture the optional headers after rendering succeeds. Recording failures are logged and the rendered subscription is still returned. Only the authenticated details endpoint reads these values. Formatting at read time preserves the original UA for inspection and allows updated recognition of clients.

A per-request event log would store every refresh without adding information to the requested list of pairs. Tracking at the proxy layer would describe a different event. The records describe subscription downloads and contain client-supplied values.

Each effective profile has an owner, stable config ID and local revision. The empty profile before the first save uses ID and revision zero. Existing profiles start at revision one. An editor save fingerprints the decoded draft and advances the revision in the same transaction when the fingerprint changes. The first save of an existing profile establishes its fingerprint. Personal clones have independent revision counters. The stored config ID distinguishes two profiles with the same revision number.

The renderer reads the effective profile, its revision and all editor content from the same SQLite read transaction. A concurrent save or custom deletion therefore cannot label old YAML with a newer revision. Each observation records the last fetch time. The directory compares the delivered config ID and revision with the user's current personal or base profile. The subscription dialog starts on Links. The Info tab loads the observations on demand. The config editor shows the selected saved revision next to its heading.

Revision status covers changes saved in the Mihomo config editor. Changes to live traffic counters, fleet nodes or per-user proxy credentials do not advance it. The server observes a fetch. Confirming application of the returned YAML would require client acknowledgement.

A new pair makes room in the same SQLite write transaction by keeping the 31 most recently fetched existing pairs for its user and engine. A per-scope write sequence orders fetches that share a millisecond. Existing rows initially use their stored fetch time. Administrators can remove a specific pair, including empty headers, or explicitly clear the selected user’s Mihomo observations. Both operations are idempotent.
