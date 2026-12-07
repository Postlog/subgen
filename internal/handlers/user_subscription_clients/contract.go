//go:generate go tool mockgen -source=contract.go -destination contract_mocks.go -package $GOPACKAGE
package user_subscription_clients

import (
	"context"

	"github.com/postlog/subgen/internal/entity"
)

type usersRepo interface {
	SubscriptionClients(ctx context.Context, userID int64) (entity.ConfigVersion, []entity.SubscriptionClient, error)
}
