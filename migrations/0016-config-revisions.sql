ALTER TABLE subscription_configs ADD COLUMN revision INTEGER NOT NULL DEFAULT 1;
ALTER TABLE subscription_configs ADD COLUMN draft_digest BLOB;
