//go:generate go tool mockgen -source=contract.go -destination contract_mocks.go -package mirrors
package mirrors

import (
	"context"

	"github.com/postlog/subgen/internal/entity"
)

type mirrorService interface {
	InspectMirrors(ctx context.Context, publicBase string, configID *int64) ([]entity.MirrorProviderStatus, int64, error)
	Refresh(ctx context.Context, opts entity.MirrorRefreshOptions) ([]entity.MirrorRefreshResult, error)
}

type providerChecker interface {
	Check(ctx context.Context, url, format string) entity.RulesetCheckResult
}

type proxiesService interface {
	ResolveRuleProviderProxyURL(ctx context.Context, proxyIDs []int64, configID int64, providerName string) (string, error)
}
