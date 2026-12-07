CREATE TABLE subscription_clients (
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind TEXT NOT NULL,
    user_agent TEXT NOT NULL,
    hwid TEXT NOT NULL,
    -- Preserve the delivered config ID when a personal config is deleted.
    config_id INTEGER NOT NULL,
    revision INTEGER NOT NULL,
    personal INTEGER NOT NULL,
    fetched_at INTEGER NOT NULL,
    PRIMARY KEY (user_id, kind, user_agent, hwid)
) WITHOUT ROWID;
