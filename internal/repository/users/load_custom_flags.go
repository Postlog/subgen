package users

import (
	"context"
	"fmt"

	"github.com/postlog/subgen/internal/entity"
)

// loadCustomFlags marks users that own a personal mihomo subscription_configs row.
func (r *Repository) loadCustomFlags(ctx context.Context, users []entity.User) error {
	if len(users) == 0 {
		return nil
	}

	ids := make([]int64, len(users))
	byID := make(map[int64]*entity.User, len(users))

	for i := range users {
		ids[i] = users[i].ID
		byID[ids[i]] = &users[i]
	}

	rows, err := r.db.QueryContext(
		ctx,
		`SELECT user_id FROM subscription_configs
		 WHERE user_id IN (SELECT value FROM json_each(?)) AND kind = ?`,
		idsJSON(ids), entity.ConfigKindMihomo,
	)
	if err != nil {
		return fmt.Errorf("db.QueryContext: %w", err)
	}

	defer rows.Close()

	for rows.Next() {
		var uid int64
		if err := rows.Scan(&uid); err != nil {
			return fmt.Errorf("rows.Scan: %w", err)
		}

		if u, ok := byID[uid]; ok {
			u.HasCustomConfig = true
		}
	}

	return rows.Err()
}
