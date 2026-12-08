package proxies

import (
	"context"
	"fmt"
	"time"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/repository/dberr"
)

// Create inserts a new outbound proxy and its target bindings, returning its id.
func (r *Repository) Create(ctx context.Context, p entity.OutboundProxy) (int64, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin tx: %w", err)
	}

	defer tx.Rollback()

	res, err := tx.ExecContext(ctx,
		`INSERT INTO outbound_proxies(name, url, enabled, created_at) VALUES(?, ?, ?, ?)`,
		p.Name, p.URL, boolToInt(p.Enabled), time.Now().Unix(),
	)
	if err != nil {
		if dberr.IsUniqueViolation(err) {
			return 0, entity.ErrProxyNameTaken
		}

		return 0, fmt.Errorf("insert outbound_proxy: %w", err)
	}

	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("last insert id: %w", err)
	}

	if err := replaceBindings(ctx, tx, id, p.NodeIDs, p.RuleProviders); err != nil {
		return 0, err
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit: %w", err)
	}

	return id, nil
}
