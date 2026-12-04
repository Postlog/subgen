-- NULL marks users awaiting manual digest backfill after rollout.
ALTER TABLE users ADD COLUMN subscription_digest BLOB;
CREATE UNIQUE INDEX idx_users_subscription_digest ON users(subscription_digest);
