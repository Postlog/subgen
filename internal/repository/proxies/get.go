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
	out := []entity.OutboundProxy{p}
	byID := map[int64]int{p.ID: 0}

	if err := r.loadNodeBindings(ctx, out, byID); err != nil {
		return entity.OutboundProxy{}, err
	}

	if err := r.loadProviderBindings(ctx, out, byID); err != nil {
		return entity.OutboundProxy{}, err
	}

	return out[0], nil
}
