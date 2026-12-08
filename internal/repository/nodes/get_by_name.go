package nodes

import (
	"context"
	"database/sql"
	"errors"

	"github.com/postlog/subgen/internal/entity"
)

// GetByName returns one node (with its inbounds) by exact name. Missing nodes return
// entity.ErrNodeNotFound.
func (r *Repository) GetByName(ctx context.Context, name string) (*entity.Node, error) {
	var id int64
	if err := r.db.QueryRowContext(ctx, `SELECT id FROM nodes WHERE name=?`, name).Scan(&id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, entity.ErrNodeNotFound
		}

		return nil, err
	}

	return r.Get(ctx, id)
}
