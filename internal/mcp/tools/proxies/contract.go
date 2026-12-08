//go:generate go tool mockgen -source=contract.go -destination contract_mocks.go -package proxies
package proxies

import (
	"context"
	"time"

	"github.com/postlog/subgen/internal/entity"
)

type proxiesService interface {
	List(ctx context.Context) ([]entity.OutboundProxy, error)
	Get(ctx context.Context, id int64) (entity.OutboundProxy, error)
	Save(ctx context.Context, p entity.OutboundProxy) (int64, error)
	Delete(ctx context.Context, id int64) error
	Test(ctx context.Context, rawURL string) (time.Duration, error)
	ListMirroredProviders(ctx context.Context) ([]entity.MirroredProviderOption, error)
}

type nodesRepo interface {
	List(ctx context.Context) ([]entity.Node, error)
}
