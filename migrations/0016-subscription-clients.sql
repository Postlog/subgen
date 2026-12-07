CREATE TABLE subscription_clients (
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    user_agent TEXT NOT NULL,
    hwid TEXT NOT NULL,
    CHECK (user_agent <> '' OR hwid <> ''),
    PRIMARY KEY (user_id, user_agent, hwid)
) WITHOUT ROWID;
