-- Store each inbound's former display name verbatim. Stage with a slash (outside
-- the name alphabet) so the existing UNIQUE(node_id, name) also permits a node
-- with both "smart" and "RU1-smart" to rename its rows in any order.
UPDATE node_inbounds
SET name = '/' || nodes.name || '-' || node_inbounds.name
FROM nodes
WHERE nodes.id = node_inbounds.node_id;

UPDATE node_inbounds SET name = substr(name, 2);

CREATE UNIQUE INDEX idx_node_inbounds_name ON node_inbounds(name);
