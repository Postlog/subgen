//go:generate go tool mockgen -source=contract.go -destination contract_mocks.go -package $GOPACKAGE
package xuipanel

import (
	"context"

	"github.com/postlog/subgen/internal/entity"
)

type panelClient interface {
	PanelVersion(context.Context, entity.PanelTarget) (string, error)
	AttachClient(context.Context, entity.PanelTarget, string, int) error

	InboundOptions(context.Context, entity.PanelTarget) ([]entity.PanelInbound, error)
	ClientBinding(context.Context, entity.PanelTarget, string) (entity.PanelClient, []int, error)
	AttachClients(context.Context, entity.PanelTarget, []string, int) ([]string, error)
	CreateClients(context.Context, entity.PanelTarget, []entity.ClientSpec, int) ([]string, error)
	ListInbounds(ctx context.Context, t entity.PanelTarget) ([]entity.PanelInbound, error)
	AddClient(ctx context.Context, t entity.PanelTarget, inboundIDs []int, cs entity.ClientSpec) error
	DelClient(ctx context.Context, t entity.PanelTarget, email string) error
}
