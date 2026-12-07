package users

import (
	"context"
	"fmt"

	"github.com/postlog/subgen/internal/entity"
)

const deviceNamesPerPage = 20

func (r *Repository) ListDeviceNames(ctx context.Context, userID int64, page int32) ([]entity.DeviceName, bool, error) {
	offset := int64(max(page, 1)-1) * deviceNamesPerPage

	rows, err := r.db.QueryContext(ctx, `SELECT hwid, name FROM subscription_device_names
 WHERE user_id = ? ORDER BY hwid LIMIT ? OFFSET ?`, userID, deviceNamesPerPage+1, offset)
	if err != nil {
		return nil, false, fmt.Errorf("db.QueryContext: %w", err)
	}
	defer rows.Close()

	var devices []entity.DeviceName

	for rows.Next() {
		var d entity.DeviceName
		if err := rows.Scan(&d.HWID, &d.Name); err != nil {
			return nil, false, fmt.Errorf("rows.Scan: %w", err)
		}

		devices = append(devices, d)
	}

	if err := rows.Err(); err != nil {
		return nil, false, fmt.Errorf("rows.Err: %w", err)
	}

	if len(devices) > deviceNamesPerPage {
		return devices[:deviceNamesPerPage], true, nil
	}

	return devices, false, nil
}
