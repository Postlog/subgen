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

// EngineRenderer renders one engine's subscription body for a subscriber and owner,
// returning the bytes plus the response metadata (content type, filename) that engine
// needs. The registry (built in the composition root) keys these by Kind; today only
// mihomo is registered.
type EngineRenderer interface {
	Kind() entity.ConfigKind
	Render(ctx context.Context, sub *entity.Subscriber, userID int64, username string) ([]byte, RenderMeta, error)
}

// routingRepo reads one config's mihomo content (scoped by config id) for the mihomo
// renderer.
type routingRepo interface {
	SubscriptionProfile(ctx context.Context, userID int64) (mihomo.SubscriptionProfile, entity.ConfigVersion, error)
}
