package nodes

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/postlog/subgen/internal/entity"
)

// SubscriptionInbounds reads a subscriber's assignments and credentials from one SQLite snapshot.
func (r *Repository) SubscriptionInbounds(ctx context.Context, userID int64) ([]entity.SubscriptionInbound, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT n.id,n.name,n.vpn_host,n.panel_base_url,n.panel_base_path,n.token,
		i.id,i.name,i.inbound_port,i.kind,i.udp,i.settings,c.vless_uuid,COALESCE(c.vless_flow,''),COALESCE(c.vless_uuid='',0)
		FROM user_connections c JOIN node_inbounds i ON i.id=c.inbound_id JOIN nodes n ON n.id=i.node_id
		WHERE c.user_id=? ORDER BY n.name,i.id`, userID)
	if err != nil {
		return nil, fmt.Errorf("db.QueryContext: %w", err)
	}
	defer rows.Close()

	var out []entity.SubscriptionInbound

	for rows.Next() {
		var (
			row      entity.SubscriptionInbound
			settings sql.NullString
		)

		in := &row.Inbound
		if err := rows.Scan(&row.NodeID, &row.NodeName, &row.Host, &row.Target.BaseURL, &row.Target.BasePath, &row.Target.Token,
			&in.ID, &in.Name, &in.Port, &in.Kind, &in.UDP, &settings, &row.UUID, &row.Flow, &row.Pending); err != nil {
			return nil, fmt.Errorf("rows.Scan: %w", err)
		}

		if err := applyKindSettings(in, in.Kind, settings); err != nil {
			return nil, err
		}

		out = append(out, row)
	}

	return out, rows.Err()
}
