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

	rows, err := r.db.QueryContext(ctx, `SELECT c.user_id,COUNT(*),SUM(c.config_id=v.config_id AND c.revision=v.revision)
 FROM subscription_clients c JOIN mihomo_user_versions v ON v.user_id=c.user_id
 WHERE c.user_id IN (SELECT value FROM json_each(?)) AND c.kind=? GROUP BY c.user_id`, idsJSON(ids), entity.ConfigKindMihomo)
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
