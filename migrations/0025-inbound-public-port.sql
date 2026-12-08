-- Optional client-facing port override when a 3x-ui inbound listens on an internal
-- port behind an L4 proxy or SNI multiplexer (e.g. Caddy L4 on 443/TCP forwarding to
-- 3x-ui on 24446/TCP). NULL falls back to inbound_port.
ALTER TABLE node_inbounds ADD COLUMN public_port INTEGER;
