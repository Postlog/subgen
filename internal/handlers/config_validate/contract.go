//go:generate go tool mockgen -source=contract.go -destination contract_mocks.go -package config_validate
package config_validate

import (
	"context"

	"github.com/postlog/subgen/internal/mihomo"
	"github.com/postlog/subgen/internal/service/mihomocfg"
)

type mihomocfgService interface {
	Validate(ctx context.Context, userID *int64, draft mihomo.ConfigDraft) (mihomocfg.ValidationResult, error)
}
