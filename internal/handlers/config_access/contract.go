//go:generate go tool mockgen -source=contract.go -destination contract_mocks.go -package config_access
package config_access

import (
	"context"

	"github.com/postlog/subgen/internal/entity"
)

type usersRepo interface {
	ProfileCoverage(context.Context, entity.ConfigKind) (entity.ProfileCoverage, error)
}
type provisioningService interface {
	GrantProfileInbound(context.Context, int64, int64) (entity.GrantBatch, error)
}
