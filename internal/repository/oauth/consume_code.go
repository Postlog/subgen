package oauth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/postlog/subgen/internal/entity"
)

// ConsumeCode atomically marks an authorization code as used and records familyID on it.
// If the code was already consumed (replay per RFC 9700 §4.5), any token family issued
// from it is immediately revoked in the same transaction and entity.ErrOAuthCodeReplay is returned.
func (r *Repository) ConsumeCode(ctx context.Context, codeHash, familyID string, now int64) (*entity.OAuthCode, error) {
	var (
		code    entity.OAuthCode
		replied bool
	)

	err := r.withImmediateTx(ctx, func(conn *sql.Conn) error {
		err := conn.QueryRowContext(
			ctx,
			`SELECT code_hash, client_id, redirect_uri, code_challenge,
			        resource, scope, family_id, expires_at, used_at
			 FROM mcp_oauth_codes WHERE code_hash = ?`,
			codeHash,
		).Scan(
			&code.CodeHash, &code.ClientID, &code.RedirectURI, &code.CodeChallenge,
			&code.Resource, &code.Scope, &code.FamilyID, &code.ExpiresAt, &code.UsedAt,
		)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return entity.ErrOAuthInvalidGrant
			}

			return fmt.Errorf("oauth.ConsumeCode select: %w", err)
		}

		if code.UsedAt > 0 {
			if code.FamilyID != "" {
				if _, err := conn.ExecContext(
					ctx,
					`UPDATE mcp_oauth_tokens SET revoked_at = ?
					 WHERE family_id = ? AND revoked_at = 0`,
					now, code.FamilyID,
				); err != nil {
					return fmt.Errorf("oauth.ConsumeCode revoke family: %w", err)
				}
			}

			// Commit the revocation, then signal replay to the caller.
			replied = true

			return nil
		}

		if code.ExpiresAt <= now {
			return entity.ErrOAuthInvalidGrant
		}

		res, err := conn.ExecContext(
			ctx,
			`UPDATE mcp_oauth_codes SET used_at = ?, family_id = ?
			 WHERE code_hash = ? AND used_at = 0`,
			now, familyID, codeHash,
		)
		if err != nil {
			return fmt.Errorf("oauth.ConsumeCode update: %w", err)
		}

		affected, err := res.RowsAffected()
		if err != nil {
			return fmt.Errorf("oauth.ConsumeCode rows: %w", err)
		}

		if affected == 0 {
			replied = true

			return nil
		}

		code.UsedAt = now
		code.FamilyID = familyID

		return nil
	})
	if err != nil {
		return nil, err
	}

	if replied {
		return nil, entity.ErrOAuthCodeReplay
	}

	return &code, nil
}
