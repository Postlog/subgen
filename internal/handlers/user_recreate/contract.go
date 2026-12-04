//go:generate go tool mockgen -source=contract.go -destination contract_mocks.go -package user_recreate
package user_recreate

import "context"

// usersUseCase re-provisions a user's panel clients.
type usersUseCase interface {
	RecreateUser(ctx context.Context, id int64) error
}
