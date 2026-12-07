# Track rendered delivery digests for subscription client freshness

Editor revisions (`vN`) only reflect saves in the Mihomo Config editor, so changes to inbound parameters, node VPN hosts, user connections, credentials, `PUBLIC_BASE_URL`, or renderer logic leave previously fetched clients appearing current while their YAML is stale.

Record a canonical SHA-256 digest of each delivered subscription on `subscription_clients` and compare it against the user's current locally rendered subscription when reporting outdated clients in the Users directory and Info modal.
