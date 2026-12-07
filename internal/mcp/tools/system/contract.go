//go:generate go tool mockgen -source=contract.go -destination contract_mocks.go -package system
package system

import (
	"context"

	"github.com/postlog/subgen/internal/entity"
)

type statusRepo interface {
	Summary(ctx context.Context) (entity.ServiceStatus, error)
}
