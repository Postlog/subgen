package users

import (
	"context"
	"time"

	"github.com/postlog/subgen/internal/entity"
)

// GrantHysteria adds only missing assignments to the current audience in one statement.
func (r *Repository) GrantHysteria(ctx context.Context, kind entity.ConfigKind, inboundID int64) (int64, error) {
	res, err := r.db.ExecContext(ctx, `INSERT INTO user_connections(user_id,inbound_id,created_at)
		SELECT u.id,i.id,? FROM users u JOIN node_inbounds i ON i.id=? AND i.kind=?
		WHERE u.id NOT IN (`+customOwners+`)
		AND NOT EXISTS (SELECT 1 FROM user_connections c WHERE c.user_id=u.id AND c.inbound_id=i.id)
		ON CONFLICT(user_id,inbound_id) DO NOTHING`, time.Now().Unix(), inboundID, entity.InboundKindHysteria2, kind)
	if err != nil {
		return 0, err
	}

	return res.RowsAffected()
}
