package proxies

import (
	"context"
	"fmt"

	"github.com/postlog/subgen/internal/entity"
)

// Delete removes an outbound proxy (bindings cascade).
func (r *Repository) Delete(ctx context.Context, id int64) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM outbound_proxies WHERE id=?`, id)
	if err != nil {
		return fmt.Errorf("delete outbound_proxy %d: %w", id, err)
	}

	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected: %w", err)
	}

	if n == 0 {
		return entity.ErrProxyNotFound
	}

	return nil
}
