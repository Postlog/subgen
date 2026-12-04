//go:generate go tool mockgen -source=contract.go -destination contract_mocks.go -package user_create
package user_create

import (
	"context"

	"github.com/postlog/subgen/internal/entity"
)

// usersUseCase provisions a new user.
type usersUseCase interface {
	CreateUser(ctx context.Context, p entity.UserCreateParams) (*entity.User, error)
}
