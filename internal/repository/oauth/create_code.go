package oauth

import (
	"context"
	"fmt"

	"github.com/postlog/subgen/internal/entity"
)

// CreateCode stores a single-use authorization code hash bound to PKCE S256 and resource.
func (r *Repository) CreateCode(ctx context.Context, code entity.OAuthCode) error {
	_, err := r.db.ExecContext(
		ctx,
		`INSERT INTO mcp_oauth_codes(
		   code_hash, client_id, redirect_uri, code_challenge,
		   resource, scope, family_id, expires_at, used_at
		 ) VALUES(?, ?, ?, ?, ?, ?, ?, ?, 0)`,
		code.CodeHash, code.ClientID, code.RedirectURI, code.CodeChallenge,
		code.Resource, code.Scope, code.FamilyID, code.ExpiresAt,
	)
	if err != nil {
		return fmt.Errorf("oauth.CreateCode: %w", err)
	}

	return nil
}
