package proxies

import (
	"context"
	"fmt"
)

// SetNodeProxies replaces the outbound proxy bindings for one node.
func (r *Repository) SetNodeProxies(ctx context.Context, nodeID int64, proxyIDs []int64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}

	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `DELETE FROM outbound_proxy_nodes WHERE node_id=?`, nodeID); err != nil {
		return fmt.Errorf("clear node proxies %d: %w", nodeID, err)
	}

	for _, proxyID := range proxyIDs {
		if _, err := tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO outbound_proxy_nodes(proxy_id, node_id) VALUES(?, ?)`,
			proxyID, nodeID,
		); err != nil {
			return fmt.Errorf("bind proxy %d to node %d: %w", proxyID, nodeID, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}

	return nil
}
