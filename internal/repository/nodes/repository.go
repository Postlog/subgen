// Package nodes is the repository for the fleet node registry (the nodes +
// node_inbounds tables). One public method per file.
package nodes

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/postlog/subgen/internal/entity"
)

// Repository accesses the nodes + node_inbounds tables.
type Repository struct {
	db *sql.DB
}

// New builds a nodes repository over the given database handle.
func New(db *sql.DB) *Repository { return &Repository{db: db} }

func (r *Repository) loadNodeProxies(ctx context.Context, byID map[int64]*entity.Node) error {
	if len(byID) == 0 {
		return nil
	}

	rows, err := r.db.QueryContext(ctx,
		`SELECT b.node_id, p.id, p.url, p.enabled
		 FROM outbound_proxy_nodes b
		 JOIN outbound_proxies p ON p.id = b.proxy_id
		 ORDER BY b.node_id, p.id`,
	)
	if err != nil {
		return fmt.Errorf("query outbound_proxy_nodes: %w", err)
	}

	defer rows.Close()

	for rows.Next() {
		var (
			nodeID, proxyID int64
			rawURL          string
			enabled         int
		)

		if err := rows.Scan(&nodeID, &proxyID, &rawURL, &enabled); err != nil {
			return fmt.Errorf("scan outbound_proxy_nodes: %w", err)
		}

		n := byID[nodeID]
		if n == nil {
			continue
		}

		n.ProxyIDs = append(n.ProxyIDs, proxyID)
		if enabled != 0 {
			n.ProxyURLs = append(n.ProxyURLs, rawURL)
		}
	}

	return rows.Err()
}

func (r *Repository) loadEnabledProxyURLsByNode(ctx context.Context) (map[int64][]string, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT b.node_id, p.url
		 FROM outbound_proxy_nodes b
		 JOIN outbound_proxies p ON p.id = b.proxy_id
		 WHERE p.enabled = 1
		 ORDER BY b.node_id, p.id`,
	)
	if err != nil {
		return nil, fmt.Errorf("query enabled node proxies: %w", err)
	}

	defer rows.Close()

	out := make(map[int64][]string)

	for rows.Next() {
		var (
			nodeID int64
			rawURL string
		)

		if err := rows.Scan(&nodeID, &rawURL); err != nil {
			return nil, fmt.Errorf("scan enabled node proxy: %w", err)
		}

		out[nodeID] = append(out[nodeID], rawURL)
	}

	return out, rows.Err()
}
