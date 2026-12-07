package oauth

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/repository/dberr"
)

// CreateClient inserts a dynamically registered OAuth client. Before inserting it
// purges unused clients older than 30 minutes and, if the table is at capacity,
// evicts the least-recently-used idle client that holds no active refresh token.
func (r *Repository) CreateClient(ctx context.Context, c entity.OAuthClient, now int64) error {
	urisJSON, err := json.Marshal(c.RedirectURIs)
	if err != nil {
		return fmt.Errorf("oauth.CreateClient marshal uris: %w", err)
	}

	return r.withImmediateTx(ctx, func(conn *sql.Conn) error {
		if _, err := conn.ExecContext(
			ctx,
			`DELETE FROM mcp_oauth_clients WHERE last_used_at = 0 AND created_at < ?`,
			now-unusedClientTTLSec,
		); err != nil {
			return fmt.Errorf("oauth.CreateClient prune unused: %w", err)
		}

		var count int
		if err := conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM mcp_oauth_clients`).Scan(&count); err != nil {
			return fmt.Errorf("oauth.CreateClient count: %w", err)
		}

		if count >= maxRegisteredClients {
			need := count - maxRegisteredClients + 1

			res, err := conn.ExecContext(
				ctx,
				`DELETE FROM mcp_oauth_clients
				 WHERE client_id IN (
				   SELECT c.client_id
				   FROM mcp_oauth_clients c
				   WHERE NOT EXISTS (
				     SELECT 1 FROM mcp_oauth_tokens t
				     WHERE t.client_id = c.client_id
				       AND t.revoked_at = 0
				       AND t.replaced_by = ''
				       AND t.expires_at > ?
				       AND t.family_expires_at > ?
				   )
				   ORDER BY CASE WHEN c.last_used_at = 0 THEN 0 ELSE 1 END ASC,
				            CASE WHEN c.last_used_at = 0 THEN c.created_at ELSE c.last_used_at END ASC
				   LIMIT ?
				 )`,
				now, now, need,
			)
			if err != nil {
				return fmt.Errorf("oauth.CreateClient evict lru: %w", err)
			}

			evicted, err := res.RowsAffected()
			if err != nil {
				return fmt.Errorf("oauth.CreateClient evict rows: %w", err)
			}

			if int(evicted) < need {
				return entity.ErrOAuthRateLimited
			}
		}

		_, err := conn.ExecContext(
			ctx,
			`INSERT INTO mcp_oauth_clients(
			   client_id, client_secret_hash, client_name, redirect_uris,
			   token_endpoint_auth_method, created_at, last_used_at
			 ) VALUES(?, ?, ?, ?, ?, ?, ?)`,
			c.ClientID, c.ClientSecretHash, c.ClientName, string(urisJSON),
			c.TokenEndpointAuthMethod, c.CreatedAt, c.LastUsedAt,
		)
		if err != nil {
			if dberr.IsUniqueViolation(err) {
				return entity.ErrOAuthInvalidClient
			}

			return fmt.Errorf("oauth.CreateClient insert: %w", err)
		}

		return nil
	})
}
