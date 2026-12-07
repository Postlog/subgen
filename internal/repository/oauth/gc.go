package oauth

import (
	"context"
	"database/sql"
	"fmt"
)

// GC removes expired authorization codes, long-expired/revoked refresh tokens, and
// unused DCR clients past their 30-minute TTL.
func (r *Repository) GC(ctx context.Context, now int64) error {
	return r.withImmediateTx(ctx, func(conn *sql.Conn) error {
		if _, err := conn.ExecContext(
			ctx,
			`DELETE FROM mcp_oauth_codes WHERE expires_at < ?`,
			now-expiredCodeGraceSec,
		); err != nil {
			return fmt.Errorf("oauth.GC codes: %w", err)
		}

		if _, err := conn.ExecContext(
			ctx,
			`DELETE FROM mcp_oauth_tokens
			 WHERE expires_at < ?
			    OR family_expires_at < ?
			    OR (revoked_at > 0 AND revoked_at < ?)`,
			now-staleTokenRetentionSec, now-staleTokenRetentionSec, now-staleTokenRetentionSec,
		); err != nil {
			return fmt.Errorf("oauth.GC tokens: %w", err)
		}

		if _, err := conn.ExecContext(
			ctx,
			`DELETE FROM mcp_oauth_clients WHERE last_used_at = 0 AND created_at < ?`,
			now-unusedClientTTLSec,
		); err != nil {
			return fmt.Errorf("oauth.GC clients: %w", err)
		}

		return nil
	})
}
