//go:generate go tool mockgen -source=contract.go -destination contract_mocks.go -package ruleset
package ruleset

import (
	"context"

	"github.com/postlog/subgen/internal/mihomo"
)

type routingRepo interface {
	MirroredProviders(ctx context.Context) ([]mihomo.RuleProvider, error)
}
