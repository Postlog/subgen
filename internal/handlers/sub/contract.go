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
// renders an authored rule-provider's classical-text body for the owner's effective config.
type EngineRenderer interface {
	Kind() entity.ConfigKind
	Render(ctx context.Context, sub *entity.Subscriber, userID int64, username, token string) ([]byte, RenderMeta, error)
	RenderRuleProvider(ctx context.Context, userID int64, name string) ([]byte, bool, error)
}

// routingRepo reads one config's mihomo content (scoped by config id) for the mihomo
// renderer.
type routingRepo interface {
	SubscriptionProfile(ctx context.Context, userID int64) (mihomo.SubscriptionProfile, entity.ConfigVersion, error)
	AuthoredRuleProviderMatchers(ctx context.Context, userID int64, name string) ([]mihomo.RoutingRule, bool, error)
}
