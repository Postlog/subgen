package proxies

import (
	"context"
	"fmt"
	"strings"
)

// EnabledURLsByIDs returns URLs of enabled outbound proxies matching the given IDs.
func (r *Repository) EnabledURLsByIDs(ctx context.Context, ids []int64) ([]string, error) {
	if len(ids) == 0 {
		return nil, nil
	}

	placeholders := strings.Repeat("?,", len(ids))
	placeholders = placeholders[:len(placeholders)-1]

	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}

	//nolint:gosec // placeholders contains only static "?" literals
	rows, err := r.db.QueryContext(ctx,
		`SELECT url FROM outbound_proxies WHERE enabled = 1 AND id IN (`+placeholders+`) ORDER BY id`,
		args...,
	)
	if err != nil {
		return nil, fmt.Errorf("query enabled proxy urls by ids: %w", err)
	}

	defer rows.Close()

	var urls []string

	for rows.Next() {
		var u string
		if err := rows.Scan(&u); err != nil {
			return nil, fmt.Errorf("scan proxy url: %w", err)
		}

		urls = append(urls, u)
	}

	return urls, rows.Err()
}
