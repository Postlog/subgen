package users

import (
	"context"

	"github.com/postlog/subgen/internal/entity"
)

// Get returns a user (with connections) by id.
func (r *Repository) Get(ctx context.Context, id int64) (*entity.User, error) {
	var u entity.User

	// description is nullable; database/sql scans a NULL column straight into the
	// *string (nil) and a value into a fresh string — no sql.Null* proxy needed.
	err := r.db.QueryRowContext(ctx, `SELECT id,name,sub_id,description,created_at FROM users WHERE id=?`, id).
		Scan(&u.ID, &u.Name, &u.SubID, &u.Description, &u.CreatedAt)
	if err != nil {
		return nil, err
	}

	if err := r.loadConnections(ctx, map[int64]*entity.User{u.ID: &u}, u.ID); err != nil {
		return nil, err
	}

	slice := []entity.User{u}
	if err := r.loadClientCounts(ctx, slice); err != nil {
		return nil, err
	}

	if err := r.loadCustomFlags(ctx, slice); err != nil {
		return nil, err
	}

	u = slice[0]

	return &u, nil
}
