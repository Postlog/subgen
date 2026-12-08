package proxies

import (
	"context"
	"fmt"

	"github.com/postlog/subgen/internal/entity"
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

// EnabledURLsByRuleProviders loads enabled proxy URLs for all bound rule-providers in a
// single query, keyed by (configID, providerName), avoiding N+1 queries during refresh.
func (r *Repository) EnabledURLsByRuleProviders(ctx context.Context) (map[entity.RuleProviderTarget][]string, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT b.config_id, b.provider_name, p.url
		 FROM outbound_proxy_rule_providers b
		 JOIN outbound_proxies p ON p.id = b.proxy_id
		 WHERE p.enabled = 1
		 ORDER BY b.config_id, b.provider_name, p.id`,
	)
	if err != nil {
		return nil, fmt.Errorf("query all rule-provider proxy urls: %w", err)
	}

	defer rows.Close()

	out := make(map[entity.RuleProviderTarget][]string)

	for rows.Next() {
		var (
			target entity.RuleProviderTarget
			rawURL string
		)

		if err := rows.Scan(&target.ConfigID, &target.Name, &rawURL); err != nil {
			return nil, fmt.Errorf("scan rule-provider proxy url: %w", err)
		}

		out[target] = append(out[target], rawURL)
	}

	return out, rows.Err()
}
