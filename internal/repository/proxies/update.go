package proxies

import (
	"context"
	"fmt"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/repository/dberr"
)

// Update modifies an existing outbound proxy and replaces its target bindings.
func (r *Repository) Update(ctx context.Context, p entity.OutboundProxy) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}

	defer tx.Rollback()

	res, err := tx.ExecContext(ctx,
		`UPDATE outbound_proxies SET name=?, url=?, enabled=? WHERE id=?`,
		p.Name, p.URL, boolToInt(p.Enabled), p.ID,
	)
	if err != nil {
		if dberr.IsUniqueViolation(err) {
			return entity.ErrProxyNameTaken
		}

		return fmt.Errorf("update outbound_proxy %d: %w", p.ID, err)
	}

	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected: %w", err)
	}

	if n == 0 {
		return entity.ErrProxyNotFound
	}

	if err := replaceBindings(ctx, tx, p.ID, p.NodeIDs, p.RuleProviders); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}

	return nil
}
