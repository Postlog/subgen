-- Publish catalog invalidation in the same transaction as the underlying change,
-- including foreign key cascades from custom configs and user deletion.
CREATE TABLE mirror_catalog_revision (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    revision INTEGER NOT NULL
);
INSERT INTO mirror_catalog_revision VALUES (1, 1);

CREATE TRIGGER mirror_catalog_insert AFTER INSERT ON mihomo_rule_providers WHEN NEW.mirror = 1 BEGIN
    UPDATE mirror_catalog_revision SET revision = revision + 1 WHERE id = 1;
END;
CREATE TRIGGER mirror_catalog_delete AFTER DELETE ON mihomo_rule_providers WHEN OLD.mirror = 1 BEGIN
    UPDATE mirror_catalog_revision SET revision = revision + 1 WHERE id = 1;
END;
CREATE TRIGGER mirror_catalog_update AFTER UPDATE OF config_id,name,format,url,mirror,mirror_interval ON mihomo_rule_providers
WHEN OLD.mirror = 1 OR NEW.mirror = 1 BEGIN
    UPDATE mirror_catalog_revision SET revision = revision + 1 WHERE id = 1;
END;
CREATE TRIGGER mirror_catalog_owner_update AFTER UPDATE OF user_id ON subscription_configs WHEN OLD.user_id IS NOT NEW.user_id BEGIN
    UPDATE mirror_catalog_revision SET revision = revision + 1 WHERE id = 1;
END;
