-- NULL marks observations recorded before rendered delivery digests were tracked.
ALTER TABLE subscription_clients ADD COLUMN delivered_digest BLOB;
