ALTER TABLE mihomo_profile ADD COLUMN hide_global INTEGER NOT NULL DEFAULT 0 CHECK (hide_global IN (0,1));
