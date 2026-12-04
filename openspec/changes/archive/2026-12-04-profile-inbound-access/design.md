# Base profile inbound access

## Audience and selection

The authenticated access endpoint reads the base Mihomo audience and inbound counts from one SQLite snapshot. A NULL VLESS UUID predates local credential storage and counts as assigned. An empty VLESS UUID is pending. Static Hysteria2 uses the presence of the binding. A zero denominator permits authoring a base profile before the first user exists. The grant action operates independently of unsaved routing edits.

## Provisioning

Hysteria2 uses one additive INSERT SELECT. VLESS reads the missing recipients in primary-key order, up to 32 at a time. Each page takes a fresh audience snapshot. It resolves the inbound port with the lightweight panel options endpoint and checks the identity for each recipient. Matching clients are attached in bulk with their existing identity. New clients use the panel bulk-create endpoint. Confirmations are written together. An interrupted page can be retried from the beginning and existing panel bindings are recognized by email, subId, flow, UUID and inbound. The service serializes grant pages with user provisioning; SQLite transactions never span network calls.

## Query verification

A separate run with the project SQLite driver, WAL, 10,000 users, 500 inbounds and 20% personal Mihomo configs measured warmed coverage reads at 21 ms for 200,000 assignments and 110 ms for one million on an Apple M4 Pro. The direct join took 1.69 s at one million before ANALYZE. The final plan uses the existing inbound index for totals, the unique user/inbound index for custom assignments and a partial inbound/user index for pending credentials. Bidirectional EXCEPT comparisons with the direct count matched all 500 results. At one million assignments the partial index occupied 6.64 MiB in this fixture. Repeat with `go test -tags=integration -run '^$' -bench '^BenchmarkProfileCoverage$' -benchtime=7x ./internal/repository/users`.

Granting a static inbound to 8,000 base recipients took 64–98 ms including commit, depending on assignment density; repeat grants added zero rows in 10–12 ms. A 33-recipient VLESS candidate read took 0.45–1.02 ms. Panel throughput depends on management latency, panel storage and version. The service has a single SQLite connection; simultaneous reads and writes can queue behind a coverage read.
