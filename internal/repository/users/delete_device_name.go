package users

import (
	"context"
	"fmt"
)

func (r *Repository) DeleteDeviceName(ctx context.Context, userID int64, hwid string) error {
	_, err := r.db.ExecContext(ctx, "DELETE FROM subscription_device_names WHERE user_id = ? AND hwid = ?", userID, hwid)
	if err != nil {
		return fmt.Errorf("db.ExecContext: %w", err)
	}

	return nil
}
