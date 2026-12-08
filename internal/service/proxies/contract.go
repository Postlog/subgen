//go:generate go tool mockgen -source=contract.go -destination contract_mocks.go -package proxies
package proxies

import (
	"context"

	"github.com/postlog/subgen/internal/entity"
)

type proxiesRepo interface {
	List(ctx context.Context) ([]entity.OutboundProxy, error)
	Get(ctx context.Context, id int64) (entity.OutboundProxy, error)
	Create(ctx context.Context, p entity.OutboundProxy) (int64, error)
	Update(ctx context.Context, p entity.OutboundProxy) error
	Delete(ctx context.Context, id int64) error
	ListMirroredProviders(ctx context.Context) ([]entity.MirroredProviderOption, error)
	EnabledURLsByIDs(ctx context.Context, ids []int64) ([]string, error)
	EnabledURLsByRuleProvider(ctx context.Context, configID int64, providerName string) ([]string, error)
}

type fleetService interface {
	InvalidateObservations()
}
