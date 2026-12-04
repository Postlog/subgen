-- Index pending bindings by inbound and owner so the base coverage read can
-- exclude unacknowledged VLESS bindings without fetching connection rows.
CREATE INDEX idx_uconn_pending_inbound_user ON user_connections(inbound_id, user_id)
    WHERE vless_uuid = '';
