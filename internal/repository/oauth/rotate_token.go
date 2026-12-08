package oauth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/postlog/subgen/internal/entity"
)

// RotateToken atomically exchanges an active refresh token for a replacement in the same
// family. If oldHash was already rotated or revoked (reuse detection), the entire family
// is revoked in the same transaction and entity.ErrOAuthTokenReuse is returned.
// scopeOverride, when non-empty, narrows the rotated token's scope; otherwise the prior
// token's scope is preserved.
func (r *Repository) RotateToken(
	ctx context.Context,
	clientID, oldHash, newHash, credEpoch, scopeOverride string,
	newExpiresAt, now int64,
) (*entity.OAuthRefreshToken, error) {
	var (
		reused  bool
		rotated entity.OAuthRefreshToken
	)

	err := r.withImmediateTx(ctx, func(conn *sql.Conn) error {
		var old entity.OAuthRefreshToken

		err := conn.QueryRowContext(
			ctx,
			`SELECT token_hash, family_id, client_id, cred_epoch, resource, scope,
			        expires_at, family_expires_at, revoked_at, replaced_by, created_at
			 FROM mcp_oauth_tokens WHERE token_hash = ?`,
			oldHash,
		).Scan(
			&old.TokenHash, &old.FamilyID, &old.ClientID, &old.CredEpoch, &old.Resource, &old.Scope,
			&old.ExpiresAt, &old.FamilyExpiresAt, &old.RevokedAt, &old.ReplacedBy, &old.CreatedAt,
		)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return entity.ErrOAuthInvalidGrant
			}

			return fmt.Errorf("oauth.RotateToken select: %w", err)
		}

		if old.ClientID != clientID {
			return entity.ErrOAuthInvalidGrant
		}

		if old.ReplacedBy != "" || old.RevokedAt > 0 {
			if _, err := conn.ExecContext(
				ctx,
				`UPDATE mcp_oauth_tokens SET revoked_at = ?
				 WHERE family_id = ? AND revoked_at = 0`,
				now, old.FamilyID,
			); err != nil {
				return fmt.Errorf("oauth.RotateToken revoke family: %w", err)
			}

			reused = true

			return nil
		}

		if old.CredEpoch != credEpoch || old.ExpiresAt <= now || old.FamilyExpiresAt <= now {
			return entity.ErrOAuthInvalidGrant
		}

		scope := old.Scope
		if scopeOverride != "" {
			if !scopesSubset(scopeOverride, old.Scope) {
				return entity.ErrOAuthInvalidScope
			}

			scope = scopeOverride
		}

		exp := min(newExpiresAt, old.FamilyExpiresAt)
		rotated = entity.OAuthRefreshToken{
			TokenHash:       newHash,
			FamilyID:        old.FamilyID,
			ClientID:        old.ClientID,
			CredEpoch:       old.CredEpoch,
			Resource:        old.Resource,
			Scope:           scope,
			ExpiresAt:       exp,
			FamilyExpiresAt: old.FamilyExpiresAt,
			CreatedAt:       now,
		}

		if _, err := conn.ExecContext(
			ctx,
			`INSERT INTO mcp_oauth_tokens(
			   token_hash, family_id, client_id, cred_epoch, resource, scope,
			   expires_at, family_expires_at, revoked_at, replaced_by, created_at
			 ) VALUES(?, ?, ?, ?, ?, ?, ?, ?, 0, '', ?)`,
			rotated.TokenHash, rotated.FamilyID, rotated.ClientID, rotated.CredEpoch,
			rotated.Resource, rotated.Scope, rotated.ExpiresAt, rotated.FamilyExpiresAt, rotated.CreatedAt,
		); err != nil {
			return fmt.Errorf("oauth.RotateToken insert: %w", err)
		}

		if _, err := conn.ExecContext(
			ctx,
			`UPDATE mcp_oauth_tokens SET replaced_by = ? WHERE token_hash = ?`,
			newHash, oldHash,
		); err != nil {
			return fmt.Errorf("oauth.RotateToken mark replaced: %w", err)
		}

		if _, err := conn.ExecContext(
			ctx,
			`UPDATE mcp_oauth_clients SET last_used_at = ? WHERE client_id = ?`,
			now, old.ClientID,
		); err != nil {
			return fmt.Errorf("oauth.RotateToken touch client: %w", err)
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	if reused {
		return nil, entity.ErrOAuthTokenReuse
	}

	return &rotated, nil
}

// scopesSubset reports whether every scope in requested is granted by granted (using the
// hierarchical MCPScope rank).
func scopesSubset(requested, granted string) bool {
	reqScopes, err := entity.ParseMCPScopes(requested)
	if err != nil || len(reqScopes) == 0 {
		return false
	}

	grantScopes, err := entity.ParseMCPScopes(granted)
	if err != nil || len(grantScopes) == 0 {
		return false
	}

	maxGrant := entity.MCPScope("")
	for _, g := range grantScopes {
		if g.Rank() > maxGrant.Rank() {
			maxGrant = g
		}
	}

	for _, r := range reqScopes {
		if !maxGrant.Satisfies(r) {
			return false
		}
	}

	return true
}
