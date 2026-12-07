package users

import (
	"context"
	"fmt"
)

// RecordSubscriptionClient preserves the two values from the same request.
// Repeated downloads and concurrent requests share the same per-user key.
func (r *Repository) RecordSubscriptionClient(ctx context.Context, userID int64, userAgent, hwid string) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO subscription_clients(user_id, user_agent, hwid)
 VALUES (?, ?, ?) ON CONFLICT(user_id, user_agent, hwid) DO NOTHING`, userID, userAgent, hwid)
	if err != nil {
		return fmt.Errorf("db.ExecContext: %w", err)
	}

	return nil
}
