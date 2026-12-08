-- Optional hidden flag on operator-defined proxy-groups (renders hidden: true in Mihomo YAML).
ALTER TABLE mihomo_proxy_groups ADD COLUMN hidden INTEGER NOT NULL DEFAULT 0;
