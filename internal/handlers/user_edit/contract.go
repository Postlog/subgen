//go:generate go tool mockgen -source=contract.go -destination contract_mocks.go -package user_edit
package user_edit

import (
	"context"

	"github.com/postlog/subgen/internal/entity"
)

// usersUseCase updates a user's connections and description.
type usersUseCase interface {
	EditUser(ctx context.Context, p entity.UserEditParams) error
}
