ALTER TABLE subscription_configs ADD COLUMN revision INTEGER NOT NULL DEFAULT 1;
ALTER TABLE subscription_configs ADD COLUMN draft_digest BLOB;

CREATE TABLE subscription_clients (
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind TEXT NOT NULL,
    user_agent TEXT NOT NULL,
    hwid TEXT NOT NULL,
    config_id INTEGER NOT NULL,
    revision INTEGER NOT NULL,
    personal INTEGER NOT NULL,
    fetched_at INTEGER NOT NULL,
    PRIMARY KEY (user_id, kind, user_agent, hwid)
) WITHOUT ROWID;

-- Keep the delivered ID even after a personal config is deleted. Its replacement
-- can have the same revision number under a different owner or config ID.
CREATE VIEW mihomo_user_versions AS
SELECT u.id AS user_id,
       COALESCE(p.id, b.id, 0) AS config_id,
       COALESCE(p.revision, b.revision, 0) AS revision,
       p.id IS NOT NULL AS personal
FROM users u
LEFT JOIN subscription_configs p ON COALESCE(p.user_id, 0) = u.id AND p.kind = 'mihomo'
LEFT JOIN subscription_configs b ON COALESCE(b.user_id, 0) = 0 AND b.kind = 'mihomo';
