-- 0024: per-config core-level proxy-provider refresh interval (seconds) and revision
-- bump so existing clients on the legacy inline proxies: format are flagged outdated
-- until they fetch the live proxy-providers subscription once.

ALTER TABLE mihomo_profile ADD COLUMN proxies_interval INTEGER NOT NULL DEFAULT 3600;

UPDATE subscription_configs
   SET revision = revision + 1,
       draft_digest = NULL
 WHERE kind = 'mihomo' AND revision > 0;
