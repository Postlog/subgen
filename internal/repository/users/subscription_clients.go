package users

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/postlog/subgen/internal/entity"
)

// SubscriptionClients returns observed deliveries, owner metadata, and the current target in one snapshot.
func (r *Repository) SubscriptionClients(ctx context.Context, userID int64) (entity.SubscriptionClientHistory, error) {
	var history entity.SubscriptionClientHistory

	rows, err := r.db.QueryContext(ctx, `
 SELECT u.name, u.sub_id,
        COALESCE(custom.id, base.id, 0), COALESCE(custom.revision, base.revision, 0), custom.id IS NOT NULL,
        c.user_agent, COALESCE(c.hwid, ''), COALESCE(c.config_id, 0), COALESCE(c.revision, 0),
        COALESCE(c.personal, 0), c.delivered_digest, COALESCE(c.fetched_at, 0), COALESCE(d.name, '')
 FROM users u
 LEFT JOIN subscription_configs custom ON COALESCE(custom.user_id, 0) = u.id AND custom.kind = ?1
 LEFT JOIN subscription_configs base ON COALESCE(base.user_id, 0) = 0 AND base.kind = ?1
 LEFT JOIN subscription_clients c ON c.user_id = u.id AND c.kind = ?1
 LEFT JOIN subscription_device_names d ON d.user_id = c.user_id AND d.hwid = c.hwid
 WHERE u.id = ?2
 ORDER BY c.user_agent, c.hwid`, entity.ConfigKindMihomo, userID)
	if err != nil {
		return history, fmt.Errorf("db.QueryContext: %w", err)
	}
	defer rows.Close()

	var (
		found   bool
		clients []entity.SubscriptionClient
	)

	for rows.Next() {
		found = true

		var (
			ua     sql.NullString
			digest []byte
			c      entity.SubscriptionClient
		)
		if err := rows.Scan(
			&history.UserName, &history.SubID,
			&history.Target.ID, &history.Target.Revision, &history.Target.Personal,
			&ua, &c.HWID, &c.Version.ID, &c.Version.Revision, &c.Version.Personal,
			&digest, &c.FetchedAt, &c.DeviceName,
		); err != nil {
			return history, fmt.Errorf("rows.Scan: %w", err)
		}

		if !ua.Valid {
			history.Clients = []entity.SubscriptionClient{}
			return history, nil
		}

		c.UserAgent = ua.String
		if len(digest) > 0 {
			c.DeliveredDigest = append([]byte(nil), digest...)
		}

		c.Current = c.Version == history.Target
		clients = append(clients, c)
	}

	if err := rows.Err(); err != nil {
		return history, fmt.Errorf("rows.Err: %w", err)
	}

	if !found {
		return history, entity.ErrUserNotFound
	}

	history.Clients = clients

	return history, nil
}
