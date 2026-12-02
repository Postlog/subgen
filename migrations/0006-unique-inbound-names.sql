-- Keep the oldest inbound with each name. For later duplicates, append the stable
-- id and, if that name was already in use, enough dashes to reach a free name.
-- Distinct ids give distinct candidates even after trailing dashes are added.
WITH RECURSIVE
original(id, name) AS MATERIALIZED (SELECT id, name FROM node_inbounds),
candidates(id, name) AS (
    SELECT id, name || '-' || id FROM original
    WHERE id NOT IN (SELECT MIN(id) FROM original GROUP BY name)
    UNION ALL
    SELECT c.id, c.name || '-' FROM candidates c
    WHERE EXISTS (SELECT 1 FROM original o WHERE o.name = c.name)
),
renamed(id, name) AS MATERIALIZED (
    SELECT c.id, c.name FROM candidates c
    WHERE NOT EXISTS (SELECT 1 FROM original o WHERE o.name = c.name)
)
UPDATE node_inbounds SET name = renamed.name FROM renamed WHERE node_inbounds.id = renamed.id;

CREATE UNIQUE INDEX idx_node_inbounds_name ON node_inbounds(name);
