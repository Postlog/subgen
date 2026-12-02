package users

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/postlog/subgen/internal/entity"
)

func (r *Repository) ListByIDs(ctx context.Context, ids []int64) ([]entity.User, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id,name,sub_id,description,created_at FROM users WHERE id IN (SELECT value FROM json_each(?)) ORDER BY id`, idsJSON(ids))
	if err != nil {
		return nil, fmt.Errorf("db.QueryContext: %w", err)
	}

	return r.readUsers(ctx, rows)
}

func (r *Repository) readUsers(ctx context.Context, rows *sql.Rows) ([]entity.User, error) {
	defer rows.Close()

	var (
		out []entity.User
		ids []int64
	)

	for rows.Next() {
		var u entity.User

		// description is nullable; scanned straight into the *string (nil for NULL).
		if err := rows.Scan(&u.ID, &u.Name, &u.SubID, &u.Description, &u.CreatedAt); err != nil {
			return nil, err
		}

		out = append(out, u)
		ids = append(ids, u.ID)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	byID := make(map[int64]*entity.User, len(out))
	for i := range out {
		byID[out[i].ID] = &out[i]
	}

	if err := r.loadConnectionsForIDs(ctx, byID, ids); err != nil {
		return nil, err
	}

	return out, nil
}
