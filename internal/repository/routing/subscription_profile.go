package routing

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/mihomo"
)

// SubscriptionProfile selects the effective owner, version and content from one
// SQLite snapshot, including when a concurrent save or custom deletion commits.
func (r *Repository) SubscriptionProfile(ctx context.Context, userID int64) (mihomo.SubscriptionProfile, entity.ConfigVersion, error) {
	return r.readVersionedProfile(ctx, `
 SELECT COALESCE(custom.id, base.id, 0), COALESCE(custom.revision, base.revision, 0), custom.id IS NOT NULL
 FROM users u
 LEFT JOIN subscription_configs custom ON COALESCE(custom.user_id, 0) = u.id AND custom.kind = 'mihomo'
 LEFT JOIN subscription_configs base ON COALESCE(base.user_id, 0) = 0 AND base.kind = 'mihomo'
 WHERE u.id = ?`, userID)
}

func (r *Repository) readVersionedProfile(ctx context.Context, query string, owner any) (mihomo.SubscriptionProfile, entity.ConfigVersion, error) {
	var (
		p mihomo.SubscriptionProfile
		v entity.ConfigVersion
	)

	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return p, v, fmt.Errorf("db.BeginTx: %w", err)
	}
	defer tx.Rollback()

	if err := tx.QueryRowContext(ctx, query, owner).Scan(&v.ID, &v.Revision, &v.Personal); err != nil {
		return p, v, fmt.Errorf("tx.QueryRowContext: %w", err)
	}

	if p.Profile, err = readProfile(ctx, tx, v.ID); err != nil {
		return p, v, fmt.Errorf("readProfile: %w", err)
	}

	if p.Rules, err = readRules(ctx, tx, v.ID); err != nil {
		return p, v, fmt.Errorf("readRules: %w", err)
	}

	if p.Groups, err = readProxyGroups(ctx, tx, v.ID); err != nil {
		return p, v, fmt.Errorf("readProxyGroups: %w", err)
	}

	if p.Providers, err = readRuleProviders(ctx, tx, v.ID); err != nil {
		return p, v, fmt.Errorf("readRuleProviders: %w", err)
	}

	if p.BaseYAML, err = readSetting(ctx, tx, v.ID, "base_yaml"); err != nil {
		return p, v, fmt.Errorf("readSetting: %w", err)
	}

	if p.InboundAliases, err = readInboundAliases(ctx, tx, v.ID); err != nil {
		return p, v, fmt.Errorf("readInboundAliases: %w", err)
	}

	return p, v, nil
}
