// Package proxies is the repository for operator-configured outbound proxies and their
// bindings to 3x-ui nodes and mirrored external rule-providers. One public method per file.
package proxies

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/postlog/subgen/internal/entity"
)

// Repository accesses the outbound_proxies, outbound_proxy_nodes, and
// outbound_proxy_rule_providers tables.
type Repository struct {
	db *sql.DB
}

// New builds a proxies repository over the given database handle.
func New(db *sql.DB) *Repository { return &Repository{db: db} }

func replaceBindings(ctx context.Context, tx *sql.Tx, proxyID int64, nodeIDs []int64, providers []entity.RuleProviderTarget) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM outbound_proxy_nodes WHERE proxy_id=?`, proxyID); err != nil {
		return fmt.Errorf("clear node bindings: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM outbound_proxy_rule_providers WHERE proxy_id=?`, proxyID); err != nil {
		return fmt.Errorf("clear rule-provider bindings: %w", err)
	}

	for _, nodeID := range nodeIDs {
		if _, err := tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO outbound_proxy_nodes(proxy_id, node_id) VALUES(?, ?)`,
			proxyID, nodeID,
		); err != nil {
			return fmt.Errorf("insert node binding %d: %w", nodeID, err)
		}
	}

	for _, rp := range providers {
		if _, err := tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO outbound_proxy_rule_providers(proxy_id, config_id, provider_name) VALUES(?, ?, ?)`,
			proxyID, rp.ConfigID, rp.Name,
		); err != nil {
			return fmt.Errorf("insert rule-provider binding %d/%s: %w", rp.ConfigID, rp.Name, err)
		}
	}

	return nil
}

func boolToInt(v bool) int {
	if v {
		return 1
	}

	return 0
}
