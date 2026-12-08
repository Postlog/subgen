package oauth

import (
	"context"
	"fmt"

	"github.com/postlog/subgen/internal/entity"
)

// RevokeFamily revokes all tokens in familyID (operator session revocation).
// Returns entity.ErrOAuthSessionNotFound if no active rows matched.
func (r *Repository) RevokeFamily(ctx context.Context, familyID string, now int64) error {
	res, err := r.db.ExecContext(
		ctx,
		`UPDATE mcp_oauth_tokens SET revoked_at = ? WHERE family_id = ? AND revoked_at = 0`,
		now, familyID,
	)
	if err != nil {
		return fmt.Errorf("oauth.RevokeFamily: %w", err)
	}

	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("oauth.RevokeFamily rows: %w", err)
	}

	if n == 0 {
		return entity.ErrOAuthSessionNotFound
	}

	return nil
}
