package oauth

import (
	"context"
	"fmt"

	"github.com/postlog/subgen/internal/entity"
)

// ListActiveSessions returns all currently active OAuth refresh-token families matching
// credEpoch, ordered newest-first.
func (r *Repository) ListActiveSessions(ctx context.Context, credEpoch string, now int64) ([]entity.OAuthSession, error) {
	rows, err := r.db.QueryContext(
		ctx,
		`SELECT t.family_id,
		        t.client_id,
		        COALESCE(c.client_name, ''),
		        t.scope,
		        (SELECT MIN(t2.created_at) FROM mcp_oauth_tokens t2 WHERE t2.family_id = t.family_id),
		        t.expires_at,
		        t.family_expires_at
		 FROM mcp_oauth_tokens t
		 LEFT JOIN mcp_oauth_clients c ON c.client_id = t.client_id
		 WHERE t.cred_epoch = ?
		   AND t.revoked_at = 0
		   AND t.replaced_by = ''
		   AND t.expires_at > ?
		   AND t.family_expires_at > ?
		 ORDER BY t.created_at DESC`,
		credEpoch, now, now,
	)
	if err != nil {
		return nil, fmt.Errorf("oauth.ListActiveSessions: %w", err)
	}

	defer rows.Close()

	sessions := make([]entity.OAuthSession, 0)

	for rows.Next() {
		var s entity.OAuthSession
		if err := rows.Scan(
			&s.FamilyID, &s.ClientID, &s.ClientName, &s.Scope,
			&s.CreatedAt, &s.ExpiresAt, &s.FamilyExpiresAt,
		); err != nil {
			return nil, fmt.Errorf("oauth.ListActiveSessions scan: %w", err)
		}

		sessions = append(sessions, s)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("oauth.ListActiveSessions rows: %w", err)
	}

	return sessions, nil
}
