//go:generate go tool mockgen -source=contract.go -destination contract_mocks.go -package mcp_session_revoke
package mcp_session_revoke

import "context"

type oauthService interface {
	RevokeSession(ctx context.Context, familyID string) error
	RevokeAllSessions(ctx context.Context) (int64, error)
}
