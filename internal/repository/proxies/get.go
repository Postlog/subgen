package proxies

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/postlog/subgen/internal/entity"
)

// Get returns one outbound proxy by id with its bindings, or entity.ErrProxyNotFound.
func (r *Repository) Get(ctx context.Context, id int64) (entity.OutboundProxy, error) {
	var (
		p       entity.OutboundProxy
		enabled int
	)

	err := r.db.QueryRowContext(ctx,
		`SELECT id, name, url, enabled FROM outbound_proxies WHERE id=?`, id,
	).Scan(&p.ID, &p.Name, &p.URL, &enabled)
	if errors.Is(err, sql.ErrNoRows) {
		return entity.OutboundProxy{}, entity.ErrProxyNotFound
	}

	if err != nil {
		return entity.OutboundProxy{}, fmt.Errorf("select outbound_proxy %d: %w", id, err)
	}

	p.Enabled = enabled != 0

	if err := r.loadNodeBindingsForProxy(ctx, &p); err != nil {
		return entity.OutboundProxy{}, err
	}

	if err := r.loadProviderBindingsForProxy(ctx, &p); err != nil {
		return entity.OutboundProxy{}, err
	}

	return p, nil
}

func (r *Repository) loadNodeBindingsForProxy(ctx context.Context, p *entity.OutboundProxy) error {
	rows, err := r.db.QueryContext(ctx,
		`SELECT node_id FROM outbound_proxy_nodes WHERE proxy_id = ? ORDER BY node_id`,
		p.ID,
	)
	if err != nil {
		return fmt.Errorf("query outbound_proxy_nodes for proxy %d: %w", p.ID, err)
	}

	defer rows.Close()

	for rows.Next() {
		var nodeID int64
		if err := rows.Scan(&nodeID); err != nil {
			return fmt.Errorf("scan outbound_proxy_nodes: %w", err)
		}

		p.NodeIDs = append(p.NodeIDs, nodeID)
	}

	return rows.Err()
}

func (r *Repository) loadProviderBindingsForProxy(ctx context.Context, p *entity.OutboundProxy) error {
	rows, err := r.db.QueryContext(ctx,
		`SELECT b.config_id, b.provider_name
		 FROM outbound_proxy_rule_providers b
		 JOIN mihomo_rule_providers rp
		   ON rp.config_id = b.config_id AND rp.name = b.provider_name
		 WHERE b.proxy_id = ? AND rp.source = 'external' AND rp.mirror = 1
		 ORDER BY b.config_id, b.provider_name`,
		p.ID,
	)
	if err != nil {
		return fmt.Errorf("query outbound_proxy_rule_providers for proxy %d: %w", p.ID, err)
	}

	defer rows.Close()

	for rows.Next() {
		var target entity.RuleProviderTarget
		if err := rows.Scan(&target.ConfigID, &target.Name); err != nil {
			return fmt.Errorf("scan outbound_proxy_rule_providers: %w", err)
		}

		p.RuleProviders = append(p.RuleProviders, target)
	}

	return rows.Err()
}
