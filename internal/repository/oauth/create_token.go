package oauth

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/postlog/subgen/internal/entity"
)

// CreateToken persists a newly issued refresh token and marks its client as used.
func (r *Repository) CreateToken(ctx context.Context, tok entity.OAuthRefreshToken, now int64) error {
	return r.withImmediateTx(ctx, func(conn *sql.Conn) error {
		if _, err := conn.ExecContext(
			ctx,
			`INSERT INTO mcp_oauth_tokens(
			   token_hash, family_id, client_id, cred_epoch, resource, scope,
			   expires_at, family_expires_at, revoked_at, replaced_by, created_at
			 ) VALUES(?, ?, ?, ?, ?, ?, ?, ?, 0, '', ?)`,
			tok.TokenHash, tok.FamilyID, tok.ClientID, tok.CredEpoch, tok.Resource, tok.Scope,
			tok.ExpiresAt, tok.FamilyExpiresAt, tok.CreatedAt,
		); err != nil {
			return fmt.Errorf("oauth.CreateToken insert: %w", err)
		}

		if _, err := conn.ExecContext(
			ctx,
			`UPDATE mcp_oauth_clients SET last_used_at = ? WHERE client_id = ?`,
			now, tok.ClientID,
		); err != nil {
			return fmt.Errorf("oauth.CreateToken touch client: %w", err)
		}

		return nil
	})
}
