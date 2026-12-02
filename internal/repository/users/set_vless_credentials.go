package users

import (
	"context"
	"fmt"

	"github.com/google/uuid"
)

// SetVLESSCredentials records an acknowledged binding. A nil UUID clears the cached
// binding before replacement so a failed rebind cannot serve a retired credential.
func (r *Repository) SetVLESSCredentials(ctx context.Context, userID int64, inboundIDs []int64, id uuid.UUID, flow string) error {
	credential := ""
	if id != uuid.Nil {
		credential = id.String()
	}

	_, err := r.db.ExecContext(ctx, `UPDATE user_connections SET vless_uuid=?,vless_flow=?
		WHERE user_id=? AND inbound_id IN (SELECT value FROM json_each(?))`, credential, flow, userID, idsJSON(inboundIDs))
	if err != nil {
		return fmt.Errorf("db.ExecContext: %w", err)
	}

	return nil
}
