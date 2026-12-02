CREATE TABLE mihomo_inbound_aliases (
    config_id INTEGER NOT NULL REFERENCES subscription_configs(id) ON DELETE CASCADE,
    inbound_id INTEGER NOT NULL REFERENCES node_inbounds(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    PRIMARY KEY (config_id, inbound_id),
    UNIQUE (config_id, name)
);

-- A custom name can also collide with another inbound that uses its fleet name.
CREATE VIEW mihomo_inbound_name_conflicts AS
SELECT a.config_id, n.node_id
FROM mihomo_inbound_aliases a
JOIN node_inbounds n ON n.name = a.name AND n.id <> a.inbound_id
LEFT JOIN mihomo_inbound_aliases other
       ON other.config_id = a.config_id AND other.inbound_id = n.id
WHERE other.inbound_id IS NULL;
