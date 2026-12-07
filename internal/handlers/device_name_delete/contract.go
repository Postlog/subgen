//go:generate go tool mockgen -source=contract.go -destination contract_mocks.go -package $GOPACKAGE
package device_name_delete

import "context"

type usersRepo interface {
	DeleteDeviceName(ctx context.Context, userID int64, hwid string) error
}
