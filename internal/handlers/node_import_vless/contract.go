//go:generate go tool mockgen -source=contract.go -destination contract_mocks.go -package node_import_vless
package node_import_vless

import (
	"context"

	"github.com/postlog/subgen/internal/entity"
)

// nodesService imports VLESS settings from a 3x-ui panel.
type nodesService interface {
	ImportVLESS(ctx context.Context, req entity.VLESSImportRequest) (*entity.VLESSSettings, []entity.ProxyOption, error)
}
