package proxies

import (
	"context"
	"fmt"
)

// EnabledURLsByRuleProvider returns URLs of all enabled outbound proxies bound to the
// mirrored external rule-provider identified by (configID, providerName).
func (r *Repository) EnabledURLsByRuleProvider(ctx context.Context, configID int64, providerName string) ([]string, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT p.url
		 FROM outbound_proxies p
		 JOIN outbound_proxy_rule_providers b ON b.proxy_id = p.id
		 WHERE p.enabled = 1 AND b.config_id = ? AND b.provider_name = ?
		 ORDER BY p.id`,
		configID, providerName,
	)
	if err != nil {
		return nil, fmt.Errorf("query rule-provider proxy urls: %w", err)
	}

	defer rows.Close()

	var urls []string

	for rows.Next() {
		var u string
		if err := rows.Scan(&u); err != nil {
			return nil, fmt.Errorf("scan rule-provider proxy url: %w", err)
		}

		urls = append(urls, u)
	}

	return urls, rows.Err()
}
