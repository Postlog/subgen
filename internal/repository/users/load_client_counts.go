package users

import (
	"context"
	"fmt"

	"github.com/postlog/subgen/internal/entity"
)

// loadClientCounts reads only the visible page's observations.
func (r *Repository) loadClientCounts(ctx context.Context, users []entity.User) error {
	if len(users) == 0 {
		return nil
	}

	ids := make([]int64, len(users))

	byID := make(map[int64]*entity.User, len(users))
	for i := range users {
		ids[i] = users[i].ID
		byID[ids[i]] = &users[i]
	}

	rows, err := r.db.QueryContext(ctx, `
 SELECT c.user_id, COUNT(*),
        SUM(c.config_id = COALESCE(custom.id, base.id, 0) AND c.revision = COALESCE(custom.revision, base.revision, 0))
 FROM subscription_clients c
 LEFT JOIN subscription_configs custom ON COALESCE(custom.user_id, 0) = c.user_id AND custom.kind = c.kind
 LEFT JOIN subscription_configs base ON COALESCE(base.user_id, 0) = 0 AND base.kind = c.kind
 WHERE c.user_id IN (SELECT value FROM json_each(?)) AND c.kind = ?
 GROUP BY c.user_id`, idsJSON(ids), entity.ConfigKindMihomo)
	if err != nil {
		return fmt.Errorf("db.QueryContext: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var id int64

		var total, current int
		if err := rows.Scan(&id, &total, &current); err != nil {
			return fmt.Errorf("rows.Scan: %w", err)
		}

		byID[id].ObservedClients = total
		byID[id].CurrentClients = current
	}

	return rows.Err()
}
