package oauth

import (
	"context"
	"fmt"
)

// RevokeFamilyForClient revokes all tokens in familyID owned by clientID (RFC 7009
// revocation via access token). Unknown or non-owned families are a silent no-op.
func (r *Repository) RevokeFamilyForClient(ctx context.Context, clientID, familyID string, now int64) error {
	if _, err := r.db.ExecContext(
		ctx,
		`UPDATE mcp_oauth_tokens SET revoked_at = ?
		 WHERE family_id = ? AND client_id = ? AND revoked_at = 0`,
		now, familyID, clientID,
	); err != nil {
		return fmt.Errorf("oauth.RevokeFamilyForClient: %w", err)
	}

	return nil
}
