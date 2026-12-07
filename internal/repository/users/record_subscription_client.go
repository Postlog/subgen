package users

import (
	"context"
	"fmt"
	"time"

	"github.com/postlog/subgen/internal/entity"
)

const maxSubscriptionClients = 32

// RecordSubscriptionClient updates the last delivery for a pair. Only acknowledge
// the version read in the same snapshot as the profile.
func (r *Repository) RecordSubscriptionClient(ctx context.Context, userID int64, kind entity.ConfigKind, client entity.SubscriptionClient) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("db.BeginTx: %w", err)
	}
	defer tx.Rollback()

	// A new pair needs one free slot. Keep the 31 most recently fetched
	// existing pairs, including when upgrading an already oversized history.
	_, err = tx.ExecContext(ctx, `DELETE FROM subscription_clients
 WHERE user_id = ?1 AND kind = ?2
   AND NOT EXISTS (SELECT 1 FROM subscription_clients
                   WHERE user_id = ?1 AND kind = ?2 AND user_agent = ?3 AND hwid = ?4)
   AND (user_agent, hwid) IN (
       SELECT user_agent, hwid FROM subscription_clients WHERE user_id = ?1 AND kind = ?2
       ORDER BY fetch_order DESC, fetched_at DESC, user_agent, hwid LIMIT -1 OFFSET ?5
   )`, userID, kind, client.UserAgent, client.HWID, maxSubscriptionClients-1)
	if err != nil {
		return fmt.Errorf("tx.ExecContext prune subscription clients: %w", err)
	}

	v := client.Version

	var digest any
	if len(client.DeliveredDigest) > 0 {
		digest = client.DeliveredDigest
	}

	fetchedAt := client.FetchedAt
	if fetchedAt == 0 {
		fetchedAt = time.Now().UnixMilli()
	}

	// SQLite serializes writers. The sequence orders refreshes even when their
	// millisecond timestamps coincide.
	_, err = tx.ExecContext(ctx, `INSERT INTO subscription_clients
 (user_id, kind, user_agent, hwid, config_id, revision, personal, delivered_digest, fetched_at, fetch_order)
 VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9,
         (SELECT COALESCE(MAX(fetch_order), 0) + 1 FROM subscription_clients WHERE user_id = ?1 AND kind = ?2))
 ON CONFLICT(user_id, kind, user_agent, hwid) DO UPDATE SET
     config_id = excluded.config_id, revision = excluded.revision, personal = excluded.personal,
     delivered_digest = excluded.delivered_digest,
     fetched_at = excluded.fetched_at, fetch_order = excluded.fetch_order
 WHERE excluded.fetched_at >= subscription_clients.fetched_at`, userID, kind, client.UserAgent, client.HWID, v.ID, v.Revision, v.Personal, digest, fetchedAt)
	if err != nil {
		return fmt.Errorf("tx.ExecContext record subscription client: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("tx.Commit: %w", err)
	}

	return nil
}
