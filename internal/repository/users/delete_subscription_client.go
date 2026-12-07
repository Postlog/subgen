package users

import (
	"context"
	"fmt"

	"github.com/postlog/subgen/internal/entity"
)

func (r *Repository) DeleteSubscriptionClient(ctx context.Context, userID int64, kind entity.ConfigKind, userAgent, hwid string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM subscription_clients
 WHERE user_id = ? AND kind = ? AND user_agent = ? AND hwid = ?`, userID, kind, userAgent, hwid)
	if err != nil {
		return fmt.Errorf("db.ExecContext: %w", err)
	}

	return nil
}
