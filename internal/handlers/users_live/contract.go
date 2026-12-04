//go:generate go tool mockgen -source=contract.go -destination contract_mocks.go -package users_live
package users_live

import (
	"context"

	"github.com/postlog/subgen/internal/entity"
)

type usersRepo interface {
	ListByIDs(ctx context.Context, ids []int64) ([]entity.User, error)
}
type fleetService interface {
	PanelFleet(ctx context.Context, allowCached bool) (*entity.Fleet, error)
}
