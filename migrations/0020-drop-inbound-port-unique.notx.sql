-- 0020 (no-transaction): drop UNIQUE(node_id, inbound_port) from node_inbounds so
-- inbounds on the same node can share a port number (for example TCP VLESS and UDP
-- Hysteria2 both listening on 443, or multiple logical inbounds behind a reverse proxy).
-- SQLite cannot drop a table-level UNIQUE constraint in place, so node_inbounds is
-- rebuilt while preserving ids, foreign keys, idx_node_inbounds_name, and the UDP check.

PRAGMA foreign_keys=OFF;
PRAGMA legacy_alter_table=ON;

BEGIN;

CREATE TABLE node_inbounds_new (
  id           INTEGER PRIMARY KEY AUTOINCREMENT,
  node_id      INTEGER NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
  name         TEXT NOT NULL,
  inbound_port INTEGER NOT NULL,
  kind         TEXT NOT NULL DEFAULT 'vless',
  settings     TEXT,
  udp          INTEGER NOT NULL DEFAULT 1 CHECK (udp IN (0,1) AND (kind != 'hysteria2' OR udp = 1)),
  UNIQUE(node_id, name)
);

INSERT INTO node_inbounds_new (id, node_id, name, inbound_port, kind, settings, udp)
SELECT id, node_id, name, inbound_port, kind, settings, udp FROM node_inbounds;

DROP TABLE node_inbounds;
ALTER TABLE node_inbounds_new RENAME TO node_inbounds;
CREATE UNIQUE INDEX idx_node_inbounds_name ON node_inbounds(name);

INSERT INTO schema_migrations(name, applied_at)
VALUES('0020-drop-inbound-port-unique.notx.sql', CAST(strftime('%s','now') AS INTEGER));

COMMIT;

PRAGMA legacy_alter_table=OFF;
PRAGMA foreign_keys=ON;
