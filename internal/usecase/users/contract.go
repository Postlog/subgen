//go:generate go tool mockgen -source=contract.go -destination contract_mocks.go -package users
package users

import (
	"context"

	"github.com/google/uuid"

	"github.com/postlog/subgen/internal/entity"
)

// usersRepo is the users repository subset provisioning needs.
type usersRepo interface {
	GrantRecipients(context.Context, entity.ConfigKind, entity.GrantTarget, int64, int) ([]entity.GrantRecipient, error)
	GrantHysteria(context.Context, entity.ConfigKind, int64) (int64, error)
	AcknowledgeGrants(context.Context, int64, string, []entity.GrantCredential) error
	Get(ctx context.Context, id int64) (*entity.User, error)
	Create(ctx context.Context, u *entity.User) error
	ReplaceConnections(ctx context.Context, userID int64, inboundIDs []int64) error
	SetVLESSCredentials(ctx context.Context, userID int64, inboundIDs []int64, id uuid.UUID, flow string) error
	SetDescription(ctx context.Context, userID int64, description *string) error
	Delete(ctx context.Context, id int64) error
}

// nodesRepo lists the node registry.
type nodesRepo interface {
	GrantTarget(context.Context, int64) (entity.GrantTarget, error)
	List(ctx context.Context) ([]entity.Node, error)
}

// panelService manages the external clients and inbounds for one target at a time.
type panelService interface {
	InboundOptions(context.Context, entity.PanelTarget) ([]entity.PanelInbound, error)
	ClientBinding(context.Context, entity.PanelTarget, string) (entity.PanelClient, []int, error)
	AttachClients(context.Context, entity.PanelTarget, []string, int) ([]string, error)
	CreateClients(context.Context, entity.PanelTarget, []entity.ClientSpec, int) ([]string, error)
	ListInbounds(ctx context.Context, t entity.PanelTarget) ([]entity.PanelInbound, error)
	AddClient(ctx context.Context, t entity.PanelTarget, inboundIDs []int, cs entity.ClientSpec) error
	DelClient(ctx context.Context, t entity.PanelTarget, email string) error
}

type fleetService interface {
	InvalidateObservations()
}
