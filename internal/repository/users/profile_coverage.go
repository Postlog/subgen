package users

import (
	"context"
	"fmt"

	"github.com/postlog/subgen/internal/entity"
)

// Excluding NULL keeps the base config itself out of the membership test.
const customOwners = `SELECT user_id FROM subscription_configs WHERE kind=? AND user_id IS NOT NULL`

func (r *Repository) ProfileCoverage(ctx context.Context, kind entity.ConfigKind) (entity.ProfileCoverage, error) {
	out := entity.ProfileCoverage{Assigned: make(map[int64]int)}
	// Starting from all assignments keeps coverage reads on two covering indexes.
	// Subtract custom owners, then subtract only the remaining pending VLESS rows.
	rows, err := r.db.QueryContext(ctx, `WITH custom(id) AS MATERIALIZED (`+customOwners+`),
		custom_counts AS (
			SELECT c.inbound_id, COUNT(*) AS n FROM custom
			CROSS JOIN user_connections c ON c.user_id=custom.id GROUP BY c.inbound_id
		)
		SELECT 0, (SELECT COUNT(*) FROM users) - (SELECT COUNT(*) FROM custom)
		UNION ALL
		SELECT i.id, (SELECT COUNT(*) FROM user_connections c WHERE c.inbound_id=i.id)
			- COALESCE(custom_counts.n,0)
			- CASE WHEN i.kind=? THEN (
				SELECT COUNT(*) FROM user_connections c WHERE c.inbound_id=i.id AND c.vless_uuid=''
				AND c.user_id NOT IN (SELECT id FROM custom)
			) ELSE 0 END
		FROM node_inbounds i LEFT JOIN custom_counts ON custom_counts.inbound_id=i.id`,
		kind, entity.InboundKindVLESS)
	if err != nil {
		return out, fmt.Errorf("db.QueryContext: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			id    int64
			count int
		)
		if err := rows.Scan(&id, &count); err != nil {
			return out, err
		}

		if id == 0 {
			out.Total = count
		} else {
			out.Assigned[id] = count
		}
	}

	return out, rows.Err()
}
