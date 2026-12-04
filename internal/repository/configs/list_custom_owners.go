package configs

import (
	"context"

	"github.com/postlog/subgen/internal/entity"
)

// CustomOwners projects the scope selector directly, without reading the full directory.
func (r *Repository) CustomOwners(ctx context.Context, kind entity.ConfigKind) ([]entity.User, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT u.id,u.name FROM subscription_configs c JOIN users u ON u.id=c.user_id
  WHERE c.kind=? AND c.user_id IS NOT NULL ORDER BY u.name`, kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []entity.User

	for rows.Next() {
		var u entity.User
		if err := rows.Scan(&u.ID, &u.Name); err != nil {
			return nil, err
		}

		out = append(out, u)
	}

	return out, rows.Err()
}
