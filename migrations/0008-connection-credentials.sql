-- Existing assignments retain their live-panel lookup until provisioned again.
-- NULL denotes a pre-upgrade binding. New assignments use an empty string until acknowledged.
ALTER TABLE user_connections ADD COLUMN vless_uuid TEXT;
ALTER TABLE user_connections ADD COLUMN vless_flow TEXT;
