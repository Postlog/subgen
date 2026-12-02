package users

import (
	"context"
	"fmt"

	"github.com/postlog/subgen/internal/entity"
)

// SubscriptionUsers returns the identity fields needed for matching subscription tokens.
func (r *Repository) SubscriptionUsers(ctx context.Context) ([]entity.User, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id,name,sub_id FROM users`)
	if err != nil {
		return nil, fmt.Errorf("db.QueryContext: %w", err)
	}
	defer rows.Close()

	var users []entity.User

	for rows.Next() {
		var u entity.User
		if err := rows.Scan(&u.ID, &u.Name, &u.SubID); err != nil {
			return nil, fmt.Errorf("rows.Scan: %w", err)
		}

		users = append(users, u)
	}

	return users, rows.Err()
}
