-- Pre-existing observations retain their relative order by fetched_at.
ALTER TABLE subscription_clients ADD COLUMN fetch_order INTEGER NOT NULL DEFAULT 0;
