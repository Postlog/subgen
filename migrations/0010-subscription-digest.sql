-- Existing rows are filled with the configured secret before the HTTP listener starts.
ALTER TABLE users ADD COLUMN subscription_digest BLOB;
CREATE UNIQUE INDEX idx_users_subscription_digest ON users(subscription_digest);
