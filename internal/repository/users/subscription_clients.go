package users

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/postlog/subgen/internal/entity"
)

// SubscriptionClients returns each pair once in stable order. The outer join
// distinguishes an existing user with no downloads from an unknown user.
func (r *Repository) SubscriptionClients(ctx context.Context, userID int64) ([]entity.SubscriptionClient, error) {
	rows, err := r.db.QueryContext(ctx, `
        SELECT c.user_agent, c.hwid
        FROM users u LEFT JOIN subscription_clients c ON c.user_id = u.id
        WHERE u.id = ?
        ORDER BY c.user_agent, c.hwid`, userID)
	if err != nil {
		return nil, fmt.Errorf("db.QueryContext: %w", err)
	}
	defer rows.Close()

	var clients []entity.SubscriptionClient

	for rows.Next() {
		var ua, hwid sql.NullString
		if err := rows.Scan(&ua, &hwid); err != nil {
			return nil, fmt.Errorf("rows.Scan: %w", err)
		}

		if !ua.Valid {
			return []entity.SubscriptionClient{}, nil
		}

		clients = append(clients, entity.SubscriptionClient{UserAgent: ua.String, HWID: hwid.String})
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("rows.Err: %w", err)
	}

	if clients == nil {
		return nil, entity.ErrUserNotFound
	}

	return clients, nil
}
