CREATE TABLE subscription_device_names (
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    hwid TEXT NOT NULL CHECK (hwid <> ''),
    name TEXT NOT NULL CHECK (name <> ''),
    PRIMARY KEY (user_id, hwid)
) WITHOUT ROWID;
