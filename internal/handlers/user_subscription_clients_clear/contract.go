//go:generate go tool mockgen -source=contract.go -destination contract_mocks.go -package $GOPACKAGE
package user_subscription_clients_clear

import (
	"context"

	"github.com/postlog/subgen/internal/entity"
)

type usersRepo interface {
	ClearSubscriptionClients(ctx context.Context, userID int64, kind entity.ConfigKind) error
}
