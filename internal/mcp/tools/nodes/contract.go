//go:generate go tool mockgen -source=contract.go -destination contract_mocks.go -package nodes
package nodes

import (
	"context"

	"github.com/postlog/subgen/internal/entity"
)

type nodesRepo interface {
	List(ctx context.Context) ([]entity.Node, error)
	Get(ctx context.Context, id int64) (*entity.Node, error)
	GetByName(ctx context.Context, name string) (*entity.Node, error)
	InboundUserCounts(ctx context.Context, nodeID int64) (map[int64]int, error)
}

type nodesService interface {
	Save(ctx context.Context, n entity.Node) (int64, error)
	Delete(ctx context.Context, id int64) error
	ImportVLESS(ctx context.Context, req entity.VLESSImportRequest) (*entity.VLESSSettings, []entity.ProxyOption, error)
}

type panelService interface {
	CheckVersion(ctx context.Context, t entity.PanelTarget) (version string, compatible bool, err error)
	ListInbounds(ctx context.Context, t entity.PanelTarget) ([]entity.PanelInbound, error)
}
