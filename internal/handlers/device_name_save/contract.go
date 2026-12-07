//go:generate go tool mockgen -source=contract.go -destination contract_mocks.go -package $GOPACKAGE
package device_name_save

import (
	"context"

	"github.com/postlog/subgen/internal/entity"
)

type usersUseCase interface {
	SaveDeviceName(ctx context.Context, userID int64, device entity.DeviceName) error
}
