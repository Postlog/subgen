//go:generate go tool mockgen -source=contract.go -destination contract_mocks.go -package users
package users

import (
	"context"

	"github.com/postlog/subgen/internal/entity"
)

type usersRepo interface {
	List(ctx context.Context) ([]entity.User, error)
	ListByIDs(ctx context.Context, ids []int64) ([]entity.User, error)
	ListPage(ctx context.Context, p entity.UserListParams) (entity.UserPage, error)
	Get(ctx context.Context, id int64) (*entity.User, error)
	GetByName(ctx context.Context, name string) (*entity.User, error)
}

type usersUseCase interface {
	CreateUser(ctx context.Context, p entity.UserCreateParams) (*entity.User, error)
	EditUser(ctx context.Context, p entity.UserEditParams) error
	DeleteUser(ctx context.Context, id int64) error
	RecreateUser(ctx context.Context, id int64) error
}

type subLinksService interface {
	Links(ctx context.Context, users []entity.User) (map[int64][]entity.SubLink, error)
}

type fleetService interface {
	PanelFleet(ctx context.Context) (*entity.Fleet, error)
	InvalidateObservationsThrottled() bool
}

type substatusService interface {
	ClientCounts(ctx context.Context, users []entity.User) (map[int64]entity.SubscriptionClientCounts, error)
}
