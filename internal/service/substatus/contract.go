//go:generate go tool mockgen -source=contract.go -destination contract_mocks.go -package $GOPACKAGE
package substatus

import (
	"context"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/mihomo"
)

type usersRepo interface {
	SubscriptionClientDeliveries(ctx context.Context, kind entity.ConfigKind, userIDs []int64) ([]entity.SubscriptionClientDelivery, error)
	SubscriptionClients(ctx context.Context, userID int64) (entity.SubscriptionClientHistory, error)
}

type nodesRepo interface {
	SubscriptionInbounds(ctx context.Context, userID int64) ([]entity.SubscriptionInbound, error)
	SubscriptionInboundsByUsers(ctx context.Context, userIDs []int64) (map[int64][]entity.SubscriptionInbound, error)
}

type routingRepo interface {
	SubscriptionProfile(ctx context.Context, userID int64) (mihomo.SubscriptionProfile, entity.ConfigVersion, error)
	SubscriptionProfiles(ctx context.Context, userIDs []int64) (map[int64]mihomo.SubscriptionProfile, map[int64]entity.ConfigVersion, error)
}
