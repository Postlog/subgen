-- 0027: dynamic outbound proxies for 3x-ui panel calls and mirrored external rule-provider
-- fetches. Multiple enabled proxies may target the same node or mirrored provider; each
-- outbound request selects one of the matching enabled proxies at random.
--
-- Rule-provider bindings key on (config_id, provider_name) rather than
-- mihomo_rule_providers.id because SaveMihomoConfig deletes and re-inserts provider rows
-- with new autoincrement IDs on every config save.

CREATE TABLE IF NOT EXISTS outbound_proxies (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    name       TEXT    NOT NULL UNIQUE,
    url        TEXT    NOT NULL,
    enabled    INTEGER NOT NULL DEFAULT 1 CHECK (enabled IN (0, 1)),
    created_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS outbound_proxy_nodes (
    proxy_id INTEGER NOT NULL REFERENCES outbound_proxies(id) ON DELETE CASCADE,
    node_id  INTEGER NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
    PRIMARY KEY (proxy_id, node_id)
);

CREATE INDEX IF NOT EXISTS idx_outbound_proxy_nodes_node ON outbound_proxy_nodes(node_id, proxy_id);

CREATE TABLE IF NOT EXISTS outbound_proxy_rule_providers (
    proxy_id      INTEGER NOT NULL REFERENCES outbound_proxies(id) ON DELETE CASCADE,
    config_id     INTEGER NOT NULL REFERENCES subscription_configs(id) ON DELETE CASCADE,
    provider_name TEXT    NOT NULL,
    PRIMARY KEY (proxy_id, config_id, provider_name)
);

CREATE INDEX IF NOT EXISTS idx_outbound_proxy_rp_target ON outbound_proxy_rule_providers(config_id, provider_name, proxy_id);
