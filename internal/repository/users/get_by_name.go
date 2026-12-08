package users

import (
	"context"
	"database/sql"
	"errors"

	"github.com/postlog/subgen/internal/entity"
)

// GetByName returns one user (with connections, client counts, and custom config flag)
// by exact nickname. Missing users return entity.ErrUserNotFound.
func (r *Repository) GetByName(ctx context.Context, name string) (*entity.User, error) {
	var id int64
	if err := r.db.QueryRowContext(ctx, `SELECT id FROM users WHERE name=?`, name).Scan(&id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, entity.ErrUserNotFound
		}

		return nil, err
	}

	return r.Get(ctx, id)
}
