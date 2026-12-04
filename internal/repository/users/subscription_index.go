package users

import (
	"bytes"
	"context"
	"crypto/sha256"

	"github.com/postlog/subgen/internal/token"
)

// ReindexSubscriptions adopts existing users and handles secret rotation before serving requests.
// A digest of the public token cannot itself be used as a subscription credential.
func (r *Repository) ReindexSubscriptions(ctx context.Context) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	rows, err := tx.QueryContext(ctx, `SELECT id,sub_id,subscription_digest FROM users`)
	if err != nil {
		return err
	}
	defer rows.Close()

	type change struct {
		id     int64
		digest [sha256.Size]byte
	}

	var changes []change

	for rows.Next() {
		var (
			id     int64
			subID  string
			stored []byte
		)
		if err := rows.Scan(&id, &subID, &stored); err != nil {
			return err
		}

		digest := sha256.Sum256([]byte(token.Make(r.secret, subID)))
		if !bytes.Equal(stored, digest[:]) {
			changes = append(changes, change{id, digest})
		}
	}

	if err := rows.Err(); err != nil {
		return err
	}

	for _, c := range changes {
		if _, err := tx.ExecContext(ctx, `UPDATE users SET subscription_digest=? WHERE id=?`, c.digest[:], c.id); err != nil {
			return err
		}
	}

	return tx.Commit()
}
