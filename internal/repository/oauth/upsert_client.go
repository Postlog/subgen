package oauth

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/postlog/subgen/internal/entity"
)

// UpsertClient ensures a pre-registered static OAuth client exists in SQLite so
// foreign keys from mcp_oauth_codes and mcp_oauth_tokens remain valid across restarts.
func (r *Repository) UpsertClient(ctx context.Context, c entity.OAuthClient) error {
	urisJSON, err := json.Marshal(c.RedirectURIs)
	if err != nil {
		return fmt.Errorf("oauth.UpsertClient marshal uris: %w", err)
	}

	_, err = r.db.ExecContext(
		ctx,
		`INSERT INTO mcp_oauth_clients(
		   client_id, client_secret_hash, client_name, redirect_uris,
		   token_endpoint_auth_method, created_at, last_used_at
		 ) VALUES(?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(client_id) DO UPDATE SET
		   client_secret_hash = excluded.client_secret_hash,
		   client_name = excluded.client_name,
		   redirect_uris = excluded.redirect_uris,
		   token_endpoint_auth_method = excluded.token_endpoint_auth_method,
		   last_used_at = CASE WHEN mcp_oauth_clients.last_used_at > excluded.last_used_at
		                       THEN mcp_oauth_clients.last_used_at
		                       ELSE excluded.last_used_at END`,
		c.ClientID, c.ClientSecretHash, c.ClientName, string(urisJSON),
		c.TokenEndpointAuthMethod, c.CreatedAt, c.LastUsedAt,
	)
	if err != nil {
		return fmt.Errorf("oauth.UpsertClient: %w", err)
	}

	return nil
}
