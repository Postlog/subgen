//go:generate go tool mockgen -source=contract.go -destination contract_mocks.go -package ruleset
package ruleset

import (
	"context"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/mihomo"
)

type routingRepo interface {
	MirrorRevision(ctx context.Context) (int64, error)
	MirroredProviders(ctx context.Context) ([]mihomo.RuleProvider, error)
	MirroredProvidersDetailed(ctx context.Context, configID *int64) ([]entity.MirroredProviderInfo, error)
}

type proxiesRepo interface {
	EnabledURLsByRuleProvider(ctx context.Context, configID int64, providerName string) ([]string, error)
	EnabledURLsByRuleProviders(ctx context.Context) (map[entity.RuleProviderTarget][]string, error)
}
