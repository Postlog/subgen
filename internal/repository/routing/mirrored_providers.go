package routing

import (
	"context"

	"github.com/postlog/subgen/internal/mihomo"
)

// MirroredProviders lists only configured mirrors. The base takes priority for older
// subscriptions whose mirror URL predates config scoping.
func (r *Repository) MirroredProviders(ctx context.Context) ([]mihomo.RuleProvider, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT p.config_id,p.name,p.format,p.url,p.mirror_interval
 FROM mihomo_rule_providers p JOIN subscription_configs c ON c.id=p.config_id
 WHERE p.mirror=1 ORDER BY c.user_id IS NOT NULL,c.id,p.id`)
	if err != nil {
		return nil, err
	}

	defer rows.Close()

	var out []mihomo.RuleProvider

	for rows.Next() {
		var rp mihomo.RuleProvider

		if err := rows.Scan(&rp.ConfigID, &rp.Name, &rp.Format, &rp.URL, &rp.MirrorInterval); err != nil {
			return nil, err
		}

		rp.Mirror = true
		out = append(out, rp)
	}

	return out, rows.Err()
}
