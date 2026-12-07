//go:generate go tool mockgen -source=contract.go -destination contract_mocks.go -package users
package users

import (
	"context"

	"github.com/google/uuid"

	"github.com/postlog/subgen/internal/entity"
)

// usersRepo is the users repository subset provisioning needs.
type usersRepo interface {
	SaveDeviceName(ctx context.Context, userID int64, device entity.DeviceName) error
	Get(ctx context.Context, id int64) (*entity.User, error)
	Create(ctx context.Context, u *entity.User) error
	ReplaceConnections(ctx context.Context, userID int64, inboundIDs []int64) error
	SetVLESSCredentials(ctx context.Context, userID int64, inboundIDs []int64, id uuid.UUID, flow string) error
	SetDescription(ctx context.Context, userID int64, description *string) error
	Delete(ctx context.Context, id int64) error
}

// nodesRepo lists the node registry.
type nodesRepo interface {
	List(ctx context.Context) ([]entity.Node, error)
}

// panelService manages the external clients and inbounds for one target at a time.
type panelService interface {
	ListInbounds(ctx context.Context, t entity.PanelTarget) ([]entity.PanelInbound, error)
	AddClient(ctx context.Context, t entity.PanelTarget, inboundIDs []int, cs entity.ClientSpec) error
	DelClient(ctx context.Context, t entity.PanelTarget, email string) error
}

type fleetService interface {
	InvalidateObservations()
}
