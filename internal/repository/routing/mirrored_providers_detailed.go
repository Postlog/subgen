package routing

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/mihomo"
)

// MirroredProvidersDetailed lists mirrored rule-providers joined with their owning config
// and user metadata, optionally scoped to one configID.
func (r *Repository) MirroredProvidersDetailed(ctx context.Context, configID *int64) ([]entity.MirroredProviderInfo, error) {
	query := `SELECT p.config_id, c.user_id, COALESCE(u.name, ''), p.name, p.behavior, p.format, p.url, p.interval, p.mirror_interval
		 FROM mihomo_rule_providers p
		 JOIN subscription_configs c ON c.id = p.config_id
		 LEFT JOIN users u ON u.id = c.user_id
		 WHERE p.mirror = 1`

	var args []any

	if configID != nil && *configID > 0 {
		query += ` AND p.config_id = ?`

		args = append(args, *configID)
	}

	query += ` ORDER BY c.user_id IS NOT NULL, c.id, p.id`

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("routing.MirroredProvidersDetailed: %w", err)
	}

	defer rows.Close()

	out := make([]entity.MirroredProviderInfo, 0)

	for rows.Next() {
		var (
			info entity.MirroredProviderInfo
			uid  sql.NullInt64
		)

		if err := rows.Scan(
			&info.ConfigID, &uid, &info.UserName,
			&info.Name, &info.Behavior, &info.Format, &info.URL, &info.Interval, &info.MirrorInterval,
		); err != nil {
			return nil, fmt.Errorf("routing.MirroredProvidersDetailed scan: %w", err)
		}

		if uid.Valid {
			v := uid.Int64
			info.UserID = &v
		}

		info.File = (mihomo.RuleProvider{Name: info.Name, Format: info.Format}).File()
		out = append(out, info)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("routing.MirroredProvidersDetailed rows: %w", err)
	}

	return out, nil
}
