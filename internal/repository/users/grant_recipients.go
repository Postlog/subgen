package users

import (
	"context"

	"github.com/postlog/subgen/internal/entity"
)

// GrantRecipients returns one keyset page. NULL is an assigned pre-upgrade VLESS binding.
func (r *Repository) GrantRecipients(ctx context.Context, kind entity.ConfigKind, target entity.GrantTarget, after int64, limit int) ([]entity.GrantRecipient, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT u.id,u.name,u.sub_id,EXISTS(
		SELECT 1 FROM user_connections c JOIN node_inbounds i ON i.id=c.inbound_id
		WHERE c.user_id=u.id AND i.node_id=? AND i.kind=? AND c.vless_uuid IS NOT '')
		FROM users u LEFT JOIN user_connections c ON c.user_id=u.id AND c.inbound_id=?
		WHERE u.id>? AND u.id NOT IN (`+customOwners+`) AND (c.id IS NULL OR c.vless_uuid='')
		ORDER BY u.id LIMIT ?`, target.NodeID, entity.InboundKindVLESS, target.Inbound.ID, after, kind, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []entity.GrantRecipient

	for rows.Next() {
		var u entity.GrantRecipient
		if err := rows.Scan(&u.ID, &u.Name, &u.SubID, &u.OnPanel); err != nil {
			return nil, err
		}

		out = append(out, u)
	}

	return out, rows.Err()
}
