//go:generate go tool mockgen -source=contract.go -destination contract_mocks.go -package proxy_password
package proxy_password

import (
	"context"

	"github.com/postlog/subgen/internal/entity"
)

type proxiesService interface {
	Get(ctx context.Context, id int64) (entity.OutboundProxy, error)
}
