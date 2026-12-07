package oauth

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/postlog/subgen/internal/entity"
)

// GetClient loads an OAuth client by client_id. Missing clients return entity.ErrOAuthInvalidClient.
func (r *Repository) GetClient(ctx context.Context, clientID string) (*entity.OAuthClient, error) {
	var (
		c        entity.OAuthClient
		urisJSON string
	)

	err := r.db.QueryRowContext(
		ctx,
		`SELECT client_id, client_secret_hash, client_name, redirect_uris,
		        token_endpoint_auth_method, created_at, last_used_at
		 FROM mcp_oauth_clients WHERE client_id = ?`,
		clientID,
	).Scan(
		&c.ClientID, &c.ClientSecretHash, &c.ClientName, &urisJSON,
		&c.TokenEndpointAuthMethod, &c.CreatedAt, &c.LastUsedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, entity.ErrOAuthInvalidClient
		}

		return nil, fmt.Errorf("oauth.GetClient: %w", err)
	}

	if err := json.Unmarshal([]byte(urisJSON), &c.RedirectURIs); err != nil {
		return nil, fmt.Errorf("oauth.GetClient unmarshal uris: %w", err)
	}

	return &c, nil
}
