ALTER TABLE node_inbounds ADD COLUMN udp INTEGER NOT NULL DEFAULT 1 CHECK (udp IN (0,1) AND (kind != 'hysteria2' OR udp = 1));
ALTER TABLE mihomo_profile ADD COLUMN block_unsupported_udp INTEGER NOT NULL DEFAULT 0 CHECK (block_unsupported_udp IN (0,1));
