package configs

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/postlog/subgen/internal/entity"
)

// ConfigMeta summarizes one subscription_configs row (base or custom) with its revision.
type ConfigMeta struct {
	ConfigID int64
	UserID   *int64
	UserName string
	Revision int64
}

// ListConfigMeta returns the base config metadata (nil if not yet saved) and all per-user
// custom configs for kind, ordered by user name.
func (r *Repository) ListConfigMeta(ctx context.Context, kind entity.ConfigKind) (*ConfigMeta, []ConfigMeta, error) {
	rows, err := r.db.QueryContext(
		ctx,
		`SELECT c.id, c.user_id, COALESCE(u.name, ''), c.revision
		 FROM subscription_configs c
		 LEFT JOIN users u ON u.id = c.user_id
		 WHERE c.kind = ?
		 ORDER BY c.user_id IS NOT NULL, u.name, c.id`,
		kind,
	)
	if err != nil {
		return nil, nil, fmt.Errorf("configs.ListConfigMeta: %w", err)
	}

	defer rows.Close()

	var (
		base    *ConfigMeta
		customs = make([]ConfigMeta, 0)
	)

	for rows.Next() {
		var (
			meta ConfigMeta
			uid  sql.NullInt64
		)

		if err := rows.Scan(&meta.ConfigID, &uid, &meta.UserName, &meta.Revision); err != nil {
			return nil, nil, fmt.Errorf("configs.ListConfigMeta scan: %w", err)
		}

		if uid.Valid {
			v := uid.Int64
			meta.UserID = &v
			customs = append(customs, meta)
		} else {
			cp := meta
			base = &cp
		}
	}

	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("configs.ListConfigMeta rows: %w", err)
	}

	return base, customs, nil
}
