package users

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/token"
)

// BySubscriptionToken resolves an existing link with one indexed lookup.
func (r *Repository) BySubscriptionToken(ctx context.Context, value string) (*entity.User, error) {
	digest := sha256.Sum256([]byte(value))

	var user entity.User

	err := r.db.QueryRowContext(ctx, `SELECT id,name,sub_id FROM users WHERE subscription_digest=?`, digest[:]).Scan(&user.ID, &user.Name, &user.SubID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	if !token.Match(r.secret, user.SubID, value) {
		return nil, nil
	}

	return &user, nil
}
