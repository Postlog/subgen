package users

import (
	"context"
	"fmt"

	"github.com/postlog/subgen/internal/entity"
)

// SubscriptionClientDeliveries reads the minimal delivery state (delivered version,
// digest, and current config target) for all observed clients of the requested users in
// a single query.
func (r *Repository) SubscriptionClientDeliveries(ctx context.Context, kind entity.ConfigKind, userIDs []int64) ([]entity.SubscriptionClientDelivery, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}

	rows, err := r.db.QueryContext(ctx, `
 SELECT c.user_id,
        c.config_id, c.revision, c.personal, c.delivered_digest,
        COALESCE(custom.id, base.id, 0), COALESCE(custom.revision, base.revision, 0), custom.id IS NOT NULL
 FROM subscription_clients c
 LEFT JOIN subscription_configs custom ON COALESCE(custom.user_id, 0) = c.user_id AND custom.kind = c.kind
 LEFT JOIN subscription_configs base ON COALESCE(base.user_id, 0) = 0 AND base.kind = c.kind
 WHERE c.user_id IN (SELECT value FROM json_each(?)) AND c.kind = ?`, idsJSON(userIDs), kind)
	if err != nil {
		return nil, fmt.Errorf("db.QueryContext: %w", err)
	}
	defer rows.Close()

	var out []entity.SubscriptionClientDelivery

	for rows.Next() {
		var (
			d      entity.SubscriptionClientDelivery
			digest []byte
		)
		if err := rows.Scan(
			&d.UserID,
			&d.Version.ID, &d.Version.Revision, &d.Version.Personal, &digest,
			&d.Target.ID, &d.Target.Revision, &d.Target.Personal,
		); err != nil {
			return nil, fmt.Errorf("rows.Scan: %w", err)
		}

		if len(digest) > 0 {
			d.DeliveredDigest = append([]byte(nil), digest...)
		}

		out = append(out, d)
	}

	return out, rows.Err()
}
