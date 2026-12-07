package users

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/postlog/subgen/internal/entity"
)

func (u *UseCase) SaveDeviceName(ctx context.Context, userID int64, device entity.DeviceName) error {
	device.Name = strings.TrimSpace(device.Name)
	if device.Name == "" || utf8.RuneCountInString(device.Name) > 80 {
		return entity.ErrInvalidDeviceName
	}

	if strings.TrimSpace(device.HWID) == "" {
		return entity.ErrDeviceNotObserved
	}

	if err := u.users.SaveDeviceName(ctx, userID, device); err != nil {
		return fmt.Errorf("users.SaveDeviceName: %w", err)
	}

	return nil
}
