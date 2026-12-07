//go:generate go tool mockgen -source=contract.go -destination contract_mocks.go -package $GOPACKAGE
package device_names_get

import (
	"context"

	"github.com/postlog/subgen/internal/entity"
)

type usersRepo interface {
	ListDeviceNames(ctx context.Context, userID int64, page int32) ([]entity.DeviceName, bool, error)
}
