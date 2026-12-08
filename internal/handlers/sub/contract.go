//go:generate go tool mockgen -source=contract.go -destination contract_mocks.go -package sub
package sub

import (
	"context"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/mihomo"
)

// usersRepo resolves service-owned subscription identities.
type usersRepo interface {
	RecordSubscriptionClient(ctx context.Context, userID int64, kind entity.ConfigKind, client entity.SubscriptionClient) error
	BySubscriptionToken(ctx context.Context, value string) (*entity.User, error)
}

// fleetService returns the current fleet snapshot.
type fleetService interface {
	Subscriber(ctx context.Context, user entity.User) (*entity.Subscriber, bool, error)
}

// EngineRenderer renders one engine's subscription artifacts for a subscriber and owner.
// Render returns the main config body plus its response metadata; RenderRuleProvider
// renders an authored rule-provider's classical-text body; RenderProxies /
// RenderGroupProxies / RenderInboundProxy render live proxy-provider YAML payloads,
// calling loadSub only after verifying the requested target exists in the config.
type EngineRenderer interface {
	Kind() entity.ConfigKind
	Render(ctx context.Context, sub *entity.Subscriber, userID int64, username, token string) ([]byte, RenderMeta, error)
	RenderRuleProvider(ctx context.Context, userID int64, name string) ([]byte, bool, error)
	RenderProxies(ctx context.Context, userID int64, loadSub func() (*entity.Subscriber, error)) ([]byte, error)
	RenderGroupProxies(ctx context.Context, userID int64, name string, loadSub func() (*entity.Subscriber, error)) ([]byte, bool, error)
	RenderInboundProxy(ctx context.Context, userID, inboundID int64, loadSub func() (*entity.Subscriber, error)) ([]byte, bool, error)
}

// routingRepo reads one config's mihomo content (scoped by config id) for the mihomo
// renderer.
type routingRepo interface {
	SubscriptionProfile(ctx context.Context, userID int64) (mihomo.SubscriptionProfile, entity.ConfigVersion, error)
	AuthoredRuleProviderMatchers(ctx context.Context, userID int64, name string) ([]mihomo.RoutingRule, bool, error)
	EffectiveInboundAliases(ctx context.Context, userID int64) (map[int64]string, error)
	GroupForProxies(ctx context.Context, userID int64, groupName string) (mihomo.ProxyGroup, map[int64]string, bool, error)
	InboundProxyAlias(ctx context.Context, userID, inboundID int64) (string, bool, error)
}
