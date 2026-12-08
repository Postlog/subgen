//go:generate go tool mockgen -source=contract.go -destination contract_mocks.go -package subscriptions
package subscriptions

import (
	"context"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/mihomo"
)

type usersRepo interface {
	List(ctx context.Context) ([]entity.User, error)
	Get(ctx context.Context, id int64) (*entity.User, error)
	GetByName(ctx context.Context, name string) (*entity.User, error)
	DeleteSubscriptionClient(ctx context.Context, userID int64, kind entity.ConfigKind, userAgent, hwid string) error
	ClearSubscriptionClients(ctx context.Context, userID int64, kind entity.ConfigKind) error
	ListDeviceNames(ctx context.Context, userID int64, page int32) ([]entity.DeviceName, bool, error)
	DeleteDeviceName(ctx context.Context, userID int64, hwid string) error
}

type substatusService interface {
	UserClients(ctx context.Context, userID int64) (entity.ConfigVersion, []entity.SubscriptionClient, error)
}

type usersUseCase interface {
	SaveDeviceName(ctx context.Context, userID int64, device entity.DeviceName) error
}

type fleetService interface {
	Fleet(ctx context.Context) (*entity.Fleet, error)
	Subscriber(ctx context.Context, user entity.User) (*entity.Subscriber, bool, error)
}

type routingRepo interface {
	SubscriptionProfile(ctx context.Context, userID int64) (mihomo.SubscriptionProfile, entity.ConfigVersion, error)
	AuthoredRuleProviderMatchers(ctx context.Context, userID int64, name string) ([]mihomo.RoutingRule, bool, error)
	EffectiveInboundAliases(ctx context.Context, userID int64) (map[int64]string, error)
	GroupForProxies(ctx context.Context, userID int64, groupName string) (mihomo.ProxyGroup, map[int64]string, bool, error)
	InboundProxyAlias(ctx context.Context, userID, inboundID int64) (string, bool, error)
}
