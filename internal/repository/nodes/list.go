package nodes

import (
	"context"
	"database/sql"

	"github.com/postlog/subgen/internal/entity"
)

// List returns all nodes with their inbounds, ordered by name.
func (r *Repository) List(ctx context.Context) ([]entity.Node, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id,name,vpn_host,panel_base_url,panel_base_path,token FROM nodes ORDER BY name`)
	if err != nil {
		return nil, err
	}

	defer rows.Close()

	var nodes []entity.Node

	byID := map[int64]*entity.Node{}

	for rows.Next() {
		var n entity.Node
		if err := rows.Scan(&n.ID, &n.Name, &n.VPNHost, &n.PanelBaseURL, &n.PanelBasePath, &n.Token); err != nil {
			return nil, err
		}

		nodes = append(nodes, n)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	for i := range nodes {
		byID[nodes[i].ID] = &nodes[i]
	}

	inb, err := r.db.QueryContext(ctx, `SELECT id,node_id,name,inbound_port,public_port,kind,udp,settings FROM node_inbounds`)
	if err != nil {
		return nil, err
	}

	defer inb.Close()

	for inb.Next() {
		var (
			nid        int64
			in         entity.Inbound
			publicPort sql.NullInt64
			kind       string
			settings   sql.NullString
		)

		if err := inb.Scan(&in.ID, &nid, &in.Name, &in.Port, &publicPort, &kind, &in.UDP, &settings); err != nil {
			return nil, err
		}

		if publicPort.Valid {
			in.PublicPort = int(publicPort.Int64)
		}

		if err := applyKindSettings(&in, kind, settings); err != nil {
			return nil, err
		}

		if n := byID[nid]; n != nil {
			n.Inbounds = append(n.Inbounds, in)
		}
	}

	if err := inb.Err(); err != nil {
		return nil, err
	}

	if err := r.loadNodeProxies(ctx, byID); err != nil {
		return nil, err
	}

	return nodes, nil
}
