# Proposal

Allow operators to configure multiple outbound proxies (`http`, `https`, `socks5`, `socks5h`) dynamically in the admin UI (via a dedicated `Proxy` header dialog and synchronized node-editor controls), assign them to specific 3x-ui panels and mirrored external rule providers, toggle them on/off without deleting, and randomly pick among overlapping enabled proxies per request across both the API server and the mirror-refresh cron.
