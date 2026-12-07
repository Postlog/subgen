package oauth

import (
	"context"
	"fmt"
)

// RevokeAll revokes every unrevoked OAuth refresh token across all sessions and returns
// the number of affected token rows.
func (r *Repository) RevokeAll(ctx context.Context, now int64) (int64, error) {
	res, err := r.db.ExecContext(
		ctx,
		`UPDATE mcp_oauth_tokens SET revoked_at = ? WHERE revoked_at = 0`,
		now,
	)
	if err != nil {
		return 0, fmt.Errorf("oauth.RevokeAll: %w", err)
	}

	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("oauth.RevokeAll rows: %w", err)
	}

	return n, nil
}
