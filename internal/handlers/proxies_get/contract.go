//go:generate go tool mockgen -source=contract.go -destination contract_mocks.go -package proxies_get
package proxies_get

import (
	"context"

	"github.com/postlog/subgen/internal/entity"
)

type proxiesService interface {
	List(ctx context.Context) ([]entity.OutboundProxy, error)
	ListMirroredProviders(ctx context.Context) ([]entity.MirroredProviderOption, error)
}

type nodesRepo interface {
	List(ctx context.Context) ([]entity.Node, error)
}
