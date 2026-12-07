package nodes

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/postlog/subgen/internal/entity"
)

// SubscriptionInboundsByUsers reads subscription bindings and credentials for a batch
// of users in one query, keeping each user's rows in the same (node name, inbound id)
// order as SubscriptionInbounds.
func (r *Repository) SubscriptionInboundsByUsers(ctx context.Context, userIDs []int64) (map[int64][]entity.SubscriptionInbound, error) {
	if len(userIDs) == 0 {
		return map[int64][]entity.SubscriptionInbound{}, nil
	}

	ids, err := json.Marshal(userIDs)
	if err != nil {
		return nil, fmt.Errorf("json.Marshal: %w", err)
	}

	rows, err := r.db.QueryContext(ctx, `SELECT c.user_id,
		n.id,n.name,n.vpn_host,n.panel_base_url,n.panel_base_path,n.token,
		i.id,i.name,i.inbound_port,i.kind,i.udp,i.settings,c.vless_uuid,COALESCE(c.vless_flow,''),COALESCE(c.vless_uuid='',0)
		FROM user_connections c JOIN node_inbounds i ON i.id=c.inbound_id JOIN nodes n ON n.id=i.node_id
		WHERE c.user_id IN (SELECT value FROM json_each(?))
		ORDER BY c.user_id, n.name, i.id`, string(ids))
	if err != nil {
		return nil, fmt.Errorf("db.QueryContext: %w", err)
	}
	defer rows.Close()

	out := make(map[int64][]entity.SubscriptionInbound, len(userIDs))

	for rows.Next() {
		var (
			userID   int64
			row      entity.SubscriptionInbound
			settings sql.NullString
		)

		in := &row.Inbound
		if err := rows.Scan(&userID, &row.NodeID, &row.NodeName, &row.Host, &row.Target.BaseURL, &row.Target.BasePath, &row.Target.Token,
			&in.ID, &in.Name, &in.Port, &in.Kind, &in.UDP, &settings, &row.UUID, &row.Flow, &row.Pending); err != nil {
			return nil, fmt.Errorf("rows.Scan: %w", err)
		}

		if err := applyKindSettings(in, in.Kind, settings); err != nil {
			return nil, err
		}

		out[userID] = append(out[userID], row)
	}

	return out, rows.Err()
}
