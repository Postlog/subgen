package nodes

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/postlog/subgen/internal/entity"
)

// subscriptionInboundSelect lists the shared node, inbound, and user-binding columns
// needed to build a local subscriber proxy (without panel credentials).
const subscriptionInboundSelect = `n.id,n.name,n.vpn_host,
	i.id,i.name,i.inbound_port,i.public_port,i.kind,i.udp,i.settings,
	c.vless_uuid,COALESCE(c.vless_flow,''),COALESCE(c.vless_uuid='',0)`

// SubscriptionInbounds reads a subscriber's assignments, credentials, and panel targets
// from one SQLite snapshot.
func (r *Repository) SubscriptionInbounds(ctx context.Context, userID int64) ([]entity.SubscriptionInbound, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT `+subscriptionInboundSelect+`,
		n.panel_base_url,n.panel_base_path,n.token
		FROM user_connections c JOIN node_inbounds i ON i.id=c.inbound_id JOIN nodes n ON n.id=i.node_id
		WHERE c.user_id=? ORDER BY n.name,i.id`, userID)
	if err != nil {
		return nil, fmt.Errorf("db.QueryContext: %w", err)
	}
	defer rows.Close()

	var out []entity.SubscriptionInbound

	for rows.Next() {
		var row entity.SubscriptionInbound
		if err := scanSubscriptionInbound(rows, &row, &row.Target.BaseURL, &row.Target.BasePath, &row.Target.Token); err != nil {
			return nil, err
		}

		out = append(out, row)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	if len(out) == 0 {
		return out, nil
	}

	proxyByNode, err := r.loadEnabledProxyURLsByNode(ctx)
	if err != nil {
		return nil, err
	}

	for i := range out {
		out[i].Target.ProxyURLs = proxyByNode[out[i].NodeID]
	}

	return out, nil
}

// scanSubscriptionInbound scans the shared subscriptionInboundSelect columns into row
// (prefixed by any leading columns such as user_id and followed by any trailing columns
// such as panel target fields) and decodes inbound kind settings.
func scanSubscriptionInbound(rows *sql.Rows, row *entity.SubscriptionInbound, trailing ...any) error {
	return scanSubscriptionInboundWithPrefix(rows, nil, row, trailing...)
}

func scanSubscriptionInboundWithPrefix(rows *sql.Rows, prefix []any, row *entity.SubscriptionInbound, trailing ...any) error {
	var (
		publicPort sql.NullInt64
		settings   sql.NullString
	)

	in := &row.Inbound
	dest := make([]any, 0, len(prefix)+13+len(trailing))
	dest = append(dest, prefix...)
	dest = append(dest,
		&row.NodeID, &row.NodeName, &row.Host,
		&in.ID, &in.Name, &in.Port, &publicPort, &in.Kind, &in.UDP, &settings,
		&row.UUID, &row.Flow, &row.Pending,
	)
	dest = append(dest, trailing...)

	if err := rows.Scan(dest...); err != nil {
		return fmt.Errorf("rows.Scan: %w", err)
	}

	if publicPort.Valid {
		in.PublicPort = int(publicPort.Int64)
	}

	return applyKindSettings(in, in.Kind, settings)
}
