-- 0026: explicit default-selected member flag on select proxy-group members.

ALTER TABLE mihomo_proxy_group_members ADD COLUMN is_default INTEGER NOT NULL DEFAULT 0;
