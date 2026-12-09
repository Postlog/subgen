//go:generate go tool mockgen -source=contract.go -destination contract_mocks.go -package mihomocfg
package mihomocfg

import (
	"context"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/mihomo"
	configsRepo "github.com/postlog/subgen/internal/repository/configs"
)

type configsStore interface {
	EnsureBaseConfigID(ctx context.Context, kind entity.ConfigKind) (int64, error)
	UserConfigID(ctx context.Context, userID int64, kind entity.ConfigKind) (int64, bool, error)
	CreateUserConfig(ctx context.Context, userID int64, kind entity.ConfigKind) (int64, error)
	DeleteUserConfig(ctx context.Context, userID int64, kind entity.ConfigKind) error
	ListConfigMeta(ctx context.Context, kind entity.ConfigKind) (*configsRepo.ConfigMeta, []configsRepo.ConfigMeta, error)
}

type routingStore interface {
	EditorProfile(ctx context.Context, userID *int64) (mihomo.SubscriptionProfile, entity.ConfigVersion, error)
	SaveMihomoConfigIfRevision(ctx context.Context, configID int64, expectedRevision *int64, draft mihomo.ConfigDraft) (int64, bool, error)
	ValidateInboundAliases(ctx context.Context, draft mihomo.ConfigDraft) error
}

type usersStore interface {
	Get(ctx context.Context, id int64) (*entity.User, error)
}

type nodesRepo interface {
	List(ctx context.Context) ([]entity.Node, error)
}
