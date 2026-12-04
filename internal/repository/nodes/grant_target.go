package nodes

import (
	"context"
	"database/sql"
	"errors"

	"github.com/postlog/subgen/internal/entity"
)

func (r *Repository) GrantTarget(ctx context.Context, id int64) (entity.GrantTarget, error) {
	var (
		t        entity.GrantTarget
		settings sql.NullString
	)

	err := r.db.QueryRowContext(ctx, `SELECT i.id,i.inbound_port,i.kind,i.settings,n.id,n.panel_base_url,n.panel_base_path,n.token
		FROM node_inbounds i JOIN nodes n ON n.id=i.node_id WHERE i.id=?`, id).
		Scan(&t.Inbound.ID, &t.Inbound.Port, &t.Inbound.Kind, &settings, &t.NodeID, &t.Panel.BaseURL, &t.Panel.BasePath, &t.Panel.Token)
	if errors.Is(err, sql.ErrNoRows) {
		return t, entity.ErrInboundNotFound
	}

	if err != nil {
		return t, err
	}

	return t, applyKindSettings(&t.Inbound, t.Inbound.Kind, settings)
}
