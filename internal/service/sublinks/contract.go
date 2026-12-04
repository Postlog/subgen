//go:generate go tool mockgen -source=contract.go -destination contract_mocks.go -package sublinks
package sublinks

import (
	"context"

	"github.com/postlog/subgen/internal/entity"
)

// routingRepo reads profile titles for one page of subscription links.
type routingRepo interface {
	ProfileTitles(ctx context.Context, kind entity.ConfigKind, ids []int64) (map[int64]string, error)
}
