package proxies

import (
	"context"
	"encoding/json"
	"fmt"
)

// EnabledURLsByIDs returns URLs of enabled outbound proxies matching the given IDs.
func (r *Repository) EnabledURLsByIDs(ctx context.Context, ids []int64) ([]string, error) {
	if len(ids) == 0 {
		return nil, nil
	}

	raw, err := json.Marshal(ids)
	if err != nil {
		return nil, fmt.Errorf("marshal proxy ids: %w", err)
	}

	rows, err := r.db.QueryContext(ctx,
		`SELECT url FROM outbound_proxies WHERE enabled = 1 AND id IN (SELECT value FROM json_each(?)) ORDER BY id`,
		string(raw),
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
