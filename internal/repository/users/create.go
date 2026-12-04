package users

import (
	"context"
	"crypto/sha256"
	"time"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/repository/dberr"
	"github.com/postlog/subgen/internal/token"
)

// Create inserts the user and its connections (by inbound_id) in one transaction.
// ID is set on return.
func (r *Repository) Create(ctx context.Context, u *entity.User) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	defer tx.Rollback()

	now := time.Now().Unix()

	digest := sha256.Sum256([]byte(token.Make(r.secret, u.SubID)))

	res, err := tx.ExecContext(ctx, `INSERT INTO users(name,sub_id,description,created_at,subscription_digest) VALUES(?,?,?,?,?)`, u.Name, u.SubID, u.Description, now, digest[:])
	if err != nil {
		if dberr.IsUniqueViolation(err) {
			return entity.ErrNameTaken
		}

		return err
	}

	u.ID, _ = res.LastInsertId()
	for i := range u.Connections {
		c := &u.Connections[i]
		c.UserID = u.ID
		c.CreatedAt = now

		res, err := tx.ExecContext(ctx, `INSERT INTO user_connections(user_id,inbound_id,created_at,vless_uuid) VALUES(?,?,?,'')`,
			c.UserID, c.InboundID, now)
		if err != nil {
			return err
		}

		c.ID, _ = res.LastInsertId()
	}

	return tx.Commit()
}
