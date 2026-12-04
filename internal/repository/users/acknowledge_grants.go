package users

import (
	"context"
	"encoding/json"
	"time"

	"github.com/postlog/subgen/internal/entity"
)

// AcknowledgeGrants commits the panel-confirmed subset of one page in one write.
func (r *Repository) AcknowledgeGrants(ctx context.Context, inboundID int64, flow string, confirmed []entity.GrantCredential) error {
	if len(confirmed) == 0 {
		return nil
	}

	body, err := json.Marshal(confirmed)
	if err != nil {
		return err
	}

	_, err = r.db.ExecContext(ctx, `INSERT INTO user_connections(user_id,inbound_id,created_at,vless_uuid,vless_flow)
 SELECT value->>'UserID',?,?,value->>'UUID',? FROM json_each(?) WHERE true
 ON CONFLICT(user_id,inbound_id) DO UPDATE SET vless_uuid=excluded.vless_uuid,
 vless_flow=excluded.vless_flow WHERE user_connections.vless_uuid=''`, inboundID, time.Now().Unix(), flow, string(body))

	return err
}
