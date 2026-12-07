//go:generate go tool mockgen -source=contract.go -destination contract_mocks.go -package $GOPACKAGE
package user_subscription_client_delete

import (
	"context"

	"github.com/postlog/subgen/internal/entity"
)

type usersRepo interface {
	DeleteSubscriptionClient(ctx context.Context, userID int64, kind entity.ConfigKind, userAgent, hwid string) error
}
