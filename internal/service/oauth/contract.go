//go:generate go tool mockgen -source=contract.go -destination contract_mocks.go -package oauth
package oauth

import (
	"context"

	"github.com/postlog/subgen/internal/entity"
)

type oauthRepo interface {
	CreateClient(ctx context.Context, c entity.OAuthClient, now int64) error
	UpsertClient(ctx context.Context, c entity.OAuthClient) error
	GetClient(ctx context.Context, clientID string) (*entity.OAuthClient, error)
	CreateCode(ctx context.Context, code entity.OAuthCode) error
	ConsumeCode(ctx context.Context, codeHash, familyID string, now int64) (*entity.OAuthCode, error)
	CreateToken(ctx context.Context, tok entity.OAuthRefreshToken, now int64) error
	RotateToken(ctx context.Context, clientID, oldHash, newHash, credEpoch, scopeOverride string, newExpiresAt, now int64) (*entity.OAuthRefreshToken, error)
	FamilyActive(ctx context.Context, familyID, credEpoch string, now int64) (bool, error)
	RevokeFamily(ctx context.Context, familyID string, now int64) error
	RevokeFamilyForClient(ctx context.Context, clientID, familyID string, now int64) error
	RevokeByTokenHash(ctx context.Context, clientID, tokenHash string, now int64) error
	RevokeAll(ctx context.Context, now int64) (int64, error)
	ListActiveSessions(ctx context.Context, credEpoch string, now int64) ([]entity.OAuthSession, error)
	GC(ctx context.Context, now int64) error
}
