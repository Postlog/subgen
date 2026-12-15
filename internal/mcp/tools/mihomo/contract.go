//go:generate go tool mockgen -source=contract.go -destination contract_mocks.go -package mihomo
package mihomo

import (
	"context"

	"github.com/postlog/subgen/internal/mihomo"
	configsRepo "github.com/postlog/subgen/internal/repository/configs"
	"github.com/postlog/subgen/internal/service/mihomocfg"
)

type mihomoConfigService interface {
	Get(ctx context.Context, userID *int64, fallbackToBase bool) (mihomocfg.ConfigView, error)
	Validate(ctx context.Context, userID *int64, draft mihomo.ConfigDraft) (mihomocfg.ValidationResult, error)
	Save(ctx context.Context, userID *int64, expectedRevision *int64, draft mihomo.ConfigDraft) (mihomocfg.SaveResult, error)
	Patch(ctx context.Context, userID *int64, expectedRevision *int64, patch mihomocfg.PatchInput) (mihomocfg.SaveResult, error)
	ListCustoms(ctx context.Context) (*configsRepo.ConfigMeta, []configsRepo.ConfigMeta, error)
	CreateCustom(ctx context.Context, userID int64) (configID, revision int64, err error)
	DeleteCustom(ctx context.Context, userID int64) error
}
