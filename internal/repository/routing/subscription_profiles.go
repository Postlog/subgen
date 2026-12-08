package routing

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/mihomo"
)

// SubscriptionProfiles loads each user's effective config version and the distinct
// mihomo profiles referenced by the batch in one read-only snapshot. Shared base
// configs are read once regardless of how many users on the page inherit them.
func (r *Repository) SubscriptionProfiles(ctx context.Context, userIDs []int64) (map[int64]mihomo.SubscriptionProfile, map[int64]entity.ConfigVersion, error) {
	if len(userIDs) == 0 {
		return map[int64]mihomo.SubscriptionProfile{}, map[int64]entity.ConfigVersion{}, nil
	}

	ids, err := json.Marshal(userIDs)
	if err != nil {
		return nil, nil, fmt.Errorf("json.Marshal: %w", err)
	}

	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, nil, fmt.Errorf("db.BeginTx: %w", err)
	}
	defer tx.Rollback()

	rows, err := tx.QueryContext(ctx, `
 SELECT u.id, COALESCE(custom.id, base.id, 0), COALESCE(custom.revision, base.revision, 0), custom.id IS NOT NULL
 FROM users u
 LEFT JOIN subscription_configs custom ON COALESCE(custom.user_id, 0) = u.id AND custom.kind = 'mihomo'
 LEFT JOIN subscription_configs base ON COALESCE(base.user_id, 0) = 0 AND base.kind = 'mihomo'
 WHERE u.id IN (SELECT value FROM json_each(?))`, string(ids))
	if err != nil {
		return nil, nil, fmt.Errorf("tx.QueryContext: %w", err)
	}

	versions := make(map[int64]entity.ConfigVersion, len(userIDs))
	distinct := make(map[int64]struct{}, 2)

	for rows.Next() {
		var (
			userID int64
			v      entity.ConfigVersion
		)
		if err := rows.Scan(&userID, &v.ID, &v.Revision, &v.Personal); err != nil {
			_ = rows.Close()
			return nil, nil, fmt.Errorf("rows.Scan: %w", err)
		}

		versions[userID] = v
		distinct[v.ID] = struct{}{}
	}

	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, nil, fmt.Errorf("rows.Err: %w", err)
	}

	if err := rows.Close(); err != nil {
		return nil, nil, fmt.Errorf("rows.Close: %w", err)
	}

	profiles := make(map[int64]mihomo.SubscriptionProfile, len(distinct))
	for configID := range distinct {
		p, err := readProfileContent(ctx, tx, configID, false)
		if err != nil {
			return nil, nil, err
		}

		profiles[configID] = p
	}

	return profiles, versions, nil
}
