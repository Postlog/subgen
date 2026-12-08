package routing

import (
	"context"

	"github.com/postlog/subgen/internal/mihomo"
)

// RuleProviders returns the config's rule-providers in their saved order. Authored
// providers also carry their matcher tree (Matchers); external ones leave it empty.
func (r *Repository) RuleProviders(ctx context.Context, configID int64) ([]mihomo.RuleProvider, error) {
	return readRuleProviders(ctx, r.db, configID, true)
}

func readRuleProviders(ctx context.Context, db querier, configID int64, withMatchers bool) ([]mihomo.RuleProvider, error) {
	rows, err := db.QueryContext(ctx, `SELECT id,name,source,behavior,format,mirror,url,interval,mirror_interval FROM mihomo_rule_providers WHERE config_id=? ORDER BY id`, configID)
	if err != nil {
		return nil, err
	}

	defer rows.Close()

	var out []mihomo.RuleProvider

	for rows.Next() {
		var rp mihomo.RuleProvider

		var (
			mirror int
			source string
		)

		if err := rows.Scan(&rp.ID, &rp.Name, &source, &rp.Behavior, &rp.Format, &mirror, &rp.URL, &rp.Interval, &rp.MirrorInterval); err != nil {
			return nil, err
		}

		rp.Source = mihomo.RuleProviderSource(source)
		rp.Mirror = mirror != 0
		out = append(out, rp)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	if withMatchers {
		if err := attachAuthoredMatchers(ctx, db, out); err != nil {
			return nil, err
		}

		if err := attachProviderProxies(ctx, db, configID, out); err != nil {
			return nil, err
		}
	}

	return out, nil
}

func attachProviderProxies(ctx context.Context, db querier, configID int64, providers []mihomo.RuleProvider) error {
	if len(providers) == 0 {
		return nil
	}

	byName := make(map[string]int, len(providers))
	for i, p := range providers {
		if p.Source == mihomo.RuleProviderExternal && p.Mirror {
			byName[p.Name] = i
		}
	}

	if len(byName) == 0 {
		return nil
	}

	rows, err := db.QueryContext(ctx,
		`SELECT provider_name, proxy_id FROM outbound_proxy_rule_providers WHERE config_id=? ORDER BY proxy_id`,
		configID,
	)
	if err != nil {
		return err
	}

	defer rows.Close()

	for rows.Next() {
		var (
			name    string
			proxyID int64
		)

		if err := rows.Scan(&name, &proxyID); err != nil {
			return err
		}

		if idx, ok := byName[name]; ok {
			providers[idx].ProxyIDs = append(providers[idx].ProxyIDs, proxyID)
		}
	}

	return rows.Err()
}
