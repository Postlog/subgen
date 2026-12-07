package users

import (
	"context"
	"fmt"

	"github.com/postlog/subgen/internal/entity"
)

// SaveDeviceName can rename an offline device. A first name requires an observed
// HWID in the same SQLite snapshot as the write.
func (r *Repository) SaveDeviceName(ctx context.Context, userID int64, device entity.DeviceName) error {
	res, err := r.db.ExecContext(ctx, `INSERT INTO subscription_device_names(user_id, hwid, name)
 SELECT ?1, ?2, ?3 WHERE EXISTS (SELECT 1 FROM subscription_clients WHERE user_id = ?1 AND hwid = ?2)
 OR EXISTS (SELECT 1 FROM subscription_device_names WHERE user_id = ?1 AND hwid = ?2)
 ON CONFLICT(user_id, hwid) DO UPDATE SET name = excluded.name`, userID, device.HWID, device.Name)
	if err != nil {
		return fmt.Errorf("db.ExecContext: %w", err)
	}

	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("result.RowsAffected: %w", err)
	}

	if n == 0 {
		return entity.ErrDeviceNotObserved
	}

	return nil
}
