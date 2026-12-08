//go:generate go tool mockgen -source=contract.go -destination contract_mocks.go -package mcp_sessions_get
package mcp_sessions_get

import (
	"context"

	"github.com/postlog/subgen/internal/entity"
)

type oauthService interface {
	ListSessions(ctx context.Context) ([]entity.OAuthSession, error)
}
