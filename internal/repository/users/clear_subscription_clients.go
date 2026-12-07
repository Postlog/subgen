package users

import (
	"context"
	"fmt"

	"github.com/postlog/subgen/internal/entity"
)

func (r *Repository) ClearSubscriptionClients(ctx context.Context, userID int64, kind entity.ConfigKind) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM subscription_clients
 WHERE user_id = ? AND kind = ?`, userID, kind)
	if err != nil {
		return fmt.Errorf("db.ExecContext: %w", err)
	}

	return nil
}
