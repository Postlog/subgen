package proxies

import (
	"context"
	"fmt"

	"github.com/postlog/subgen/internal/entity"
)

// List returns all configured outbound proxies ordered by name, with their node and
// mirrored rule-provider bindings populated.
func (r *Repository) List(ctx context.Context) ([]entity.OutboundProxy, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, name, url, enabled FROM outbound_proxies ORDER BY LOWER(name), id`,
	)
	if err != nil {
		return nil, fmt.Errorf("query outbound_proxies: %w", err)
	}

	defer rows.Close()

	var out []entity.OutboundProxy

	byID := make(map[int64]int)

	for rows.Next() {
		var (
			p       entity.OutboundProxy
			enabled int
		)

		if err := rows.Scan(&p.ID, &p.Name, &p.URL, &enabled); err != nil {
			return nil, fmt.Errorf("scan outbound_proxy: %w", err)
		}

		p.Enabled = enabled != 0
		byID[p.ID] = len(out)
		out = append(out, p)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate outbound_proxies: %w", err)
	}

	if len(out) == 0 {
		return out, nil
	}

	if err := r.loadNodeBindings(ctx, out, byID); err != nil {
		return nil, err
	}

	if err := r.loadProviderBindings(ctx, out, byID); err != nil {
		return nil, err
	}

	return out, nil
}

func (r *Repository) loadNodeBindings(ctx context.Context, out []entity.OutboundProxy, byID map[int64]int) error {
	rows, err := r.db.QueryContext(ctx,
		`SELECT proxy_id, node_id FROM outbound_proxy_nodes ORDER BY proxy_id, node_id`,
	)
	if err != nil {
		return fmt.Errorf("query outbound_proxy_nodes: %w", err)
	}

	defer rows.Close()

	for rows.Next() {
		var proxyID, nodeID int64
		if err := rows.Scan(&proxyID, &nodeID); err != nil {
			return fmt.Errorf("scan outbound_proxy_nodes: %w", err)
		}

		if idx, ok := byID[proxyID]; ok {
			out[idx].NodeIDs = append(out[idx].NodeIDs, nodeID)
		}
	}

	return rows.Err()
}

func (r *Repository) loadProviderBindings(ctx context.Context, out []entity.OutboundProxy, byID map[int64]int) error {
	rows, err := r.db.QueryContext(ctx,
		`SELECT b.proxy_id, b.config_id, b.provider_name
		 FROM outbound_proxy_rule_providers b
		 JOIN mihomo_rule_providers p
		   ON p.config_id = b.config_id AND p.name = b.provider_name
		 WHERE p.source = 'external' AND p.mirror = 1
		 ORDER BY b.proxy_id, b.config_id, b.provider_name`,
	)
	if err != nil {
		return fmt.Errorf("query outbound_proxy_rule_providers: %w", err)
	}

	defer rows.Close()

	for rows.Next() {
		var (
			proxyID int64
			target  entity.RuleProviderTarget
		)

		if err := rows.Scan(&proxyID, &target.ConfigID, &target.Name); err != nil {
			return fmt.Errorf("scan outbound_proxy_rule_providers: %w", err)
		}

		if idx, ok := byID[proxyID]; ok {
			out[idx].RuleProviders = append(out[idx].RuleProviders, target)
		}
	}

	return rows.Err()
}
