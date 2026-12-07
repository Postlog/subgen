package users

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/postlog/subgen/internal/entity"
)

// SubscriptionClients returns observed deliveries and the current target in one snapshot.
func (r *Repository) SubscriptionClients(ctx context.Context, userID int64) (entity.ConfigVersion, []entity.SubscriptionClient, error) {
	var target entity.ConfigVersion

	rows, err := r.db.QueryContext(ctx, `SELECT v.config_id,v.revision,v.personal,c.user_agent,
 COALESCE(c.hwid,''),COALESCE(c.config_id,0),COALESCE(c.revision,0),COALESCE(c.personal,0),COALESCE(c.fetched_at,0)
 FROM mihomo_user_versions v LEFT JOIN subscription_clients c ON c.user_id=v.user_id AND c.kind=?
 WHERE v.user_id=? ORDER BY c.user_agent,c.hwid`, entity.ConfigKindMihomo, userID)
	if err != nil {
		return target, nil, fmt.Errorf("db.QueryContext: %w", err)
	}
	defer rows.Close()

	var clients []entity.SubscriptionClient

	for rows.Next() {
		var ua sql.NullString

		var c entity.SubscriptionClient
		if err := rows.Scan(&target.ID, &target.Revision, &target.Personal, &ua, &c.HWID, &c.Version.ID, &c.Version.Revision, &c.Version.Personal, &c.FetchedAt); err != nil {
			return target, nil, fmt.Errorf("rows.Scan: %w", err)
		}

		if !ua.Valid {
			return target, []entity.SubscriptionClient{}, nil
		}

		c.UserAgent = ua.String
		c.Current = c.Version == target
		clients = append(clients, c)
	}

	if err := rows.Err(); err != nil {
		return target, nil, fmt.Errorf("rows.Err: %w", err)
	}

	if clients == nil {
		return target, nil, entity.ErrUserNotFound
	}

	return target, clients, nil
}
