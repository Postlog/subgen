//go:generate go tool mockgen -source=contract.go -destination contract_mocks.go -package proxy_save
package proxy_save

import (
	"context"

	"github.com/postlog/subgen/internal/entity"
)

type proxiesService interface {
	ComposeURLForProxy(ctx context.Context, id int64, rawURL, username, password string, keepSavedPassword bool) (string, error)
	Save(ctx context.Context, p entity.OutboundProxy) (int64, error)
}
