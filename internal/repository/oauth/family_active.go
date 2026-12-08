package oauth

import (
	"context"
	"fmt"
)

// FamilyActive reports whether familyID currently has a live, unrevoked, unreplaced
// refresh token matching credEpoch whose sliding and absolute lifetimes are still valid.
func (r *Repository) FamilyActive(ctx context.Context, familyID, credEpoch string, now int64) (bool, error) {
	var active bool

	err := r.db.QueryRowContext(
		ctx,
		`SELECT EXISTS(
		   SELECT 1 FROM mcp_oauth_tokens
		   WHERE family_id = ?
		     AND cred_epoch = ?
		     AND revoked_at = 0
		     AND replaced_by = ''
		     AND expires_at > ?
		     AND family_expires_at > ?
		 )`,
		familyID, credEpoch, now, now,
	).Scan(&active)
	if err != nil {
		return false, fmt.Errorf("oauth.FamilyActive: %w", err)
	}

	return active, nil
}
