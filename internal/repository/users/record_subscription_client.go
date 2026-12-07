package users

import (
	"context"
	"fmt"
	"time"

	"github.com/postlog/subgen/internal/entity"
)

// RecordSubscriptionClient updates the last delivery for a pair. Only acknowledge
// the version read in the same snapshot as the profile.
func (r *Repository) RecordSubscriptionClient(ctx context.Context, userID int64, kind entity.ConfigKind, client entity.SubscriptionClient) error {
	v := client.Version

	_, err := r.db.ExecContext(ctx, `INSERT INTO subscription_clients(user_id,kind,user_agent,hwid,config_id,revision,personal,fetched_at)
 VALUES (?,?,?,?,?,?,?,?)
 ON CONFLICT(user_id,kind,user_agent,hwid) DO UPDATE SET config_id=excluded.config_id,
 revision=excluded.revision,personal=excluded.personal,fetched_at=excluded.fetched_at
 WHERE excluded.fetched_at >= subscription_clients.fetched_at`, userID, kind, client.UserAgent, client.HWID, v.ID, v.Revision, v.Personal, time.Now().UnixMilli())
	if err != nil {
		return fmt.Errorf("db.ExecContext: %w", err)
	}

	return nil
}
