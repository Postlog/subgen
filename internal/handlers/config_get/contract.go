//go:generate go tool mockgen -source=contract.go -destination contract_mocks.go -package config_get
package config_get

import (
	"context"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/mihomo"
)

type usersRepo interface {
	Get(ctx context.Context, id int64) (*entity.User, error)
}

type routingRepo interface {
	EditorProfile(ctx context.Context, owner *int64) (mihomo.SubscriptionProfile, entity.ConfigVersion, error)
}
