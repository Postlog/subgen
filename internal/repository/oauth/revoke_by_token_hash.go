package oauth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// RevokeByTokenHash looks up a refresh token owned by clientID and revokes its entire
// rotation family. Per RFC 7009 §2.2, unknown or non-matching tokens return nil.
func (r *Repository) RevokeByTokenHash(ctx context.Context, clientID, tokenHash string, now int64) error {
	return r.withImmediateTx(ctx, func(conn *sql.Conn) error {
		var familyID string

		err := conn.QueryRowContext(
			ctx,
			`SELECT family_id FROM mcp_oauth_tokens WHERE token_hash = ? AND client_id = ?`,
			tokenHash, clientID,
		).Scan(&familyID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil
			}

			return fmt.Errorf("oauth.RevokeByTokenHash select: %w", err)
		}

		if _, err := conn.ExecContext(
			ctx,
			`UPDATE mcp_oauth_tokens SET revoked_at = ? WHERE family_id = ? AND revoked_at = 0`,
			now, familyID,
		); err != nil {
			return fmt.Errorf("oauth.RevokeByTokenHash revoke: %w", err)
		}

		return nil
	})
}
