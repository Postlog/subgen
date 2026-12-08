package routing

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/mihomo"
)

// SubscriptionProfile selects the effective owner, version and content from one
// SQLite snapshot, including when a concurrent save or custom deletion commits.
// Authored rule-provider matcher trees are omitted here because rendering the main
// subscription YAML only emits live provider URLs; the rules endpoint reads a single
// provider's matchers via AuthoredRuleProviderMatchers.
func (r *Repository) SubscriptionProfile(ctx context.Context, userID int64) (mihomo.SubscriptionProfile, entity.ConfigVersion, error) {
	p, v, err := r.readVersionedProfile(ctx, `
 SELECT COALESCE(custom.id, base.id, 0), COALESCE(custom.revision, base.revision, 0), custom.id IS NOT NULL
 FROM users u
 LEFT JOIN subscription_configs custom ON COALESCE(custom.user_id, 0) = u.id AND custom.kind = 'mihomo'
 LEFT JOIN subscription_configs base ON COALESCE(base.user_id, 0) = 0 AND base.kind = 'mihomo'
 WHERE u.id = ?`, userID, false)
	if errors.Is(err, sql.ErrNoRows) {
		return p, v, entity.ErrUserNotFound
	}

	return p, v, err
}

func (r *Repository) readVersionedProfile(ctx context.Context, query string, owner any, withAuthoredMatchers bool) (mihomo.SubscriptionProfile, entity.ConfigVersion, error) {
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

	p, err = readProfileContent(ctx, tx, v.ID, withAuthoredMatchers)
	if err != nil {
		return p, v, err
	}

	return p, v, nil
}

func readProfileContent(ctx context.Context, tx *sql.Tx, configID int64, withAuthoredMatchers bool) (mihomo.SubscriptionProfile, error) {
	if configID == 0 {
		return mihomo.SubscriptionProfile{}, nil
	}

	var (
		p   mihomo.SubscriptionProfile
		err error
	)

	if p.Profile, err = readProfile(ctx, tx, configID); err != nil {
		return p, fmt.Errorf("readProfile: %w", err)
	}

	if p.Rules, err = readRules(ctx, tx, configID); err != nil {
		return p, fmt.Errorf("readRules: %w", err)
	}

	if p.Groups, err = readProxyGroups(ctx, tx, configID); err != nil {
		return p, fmt.Errorf("readProxyGroups: %w", err)
	}

	if p.Providers, err = readRuleProviders(ctx, tx, configID, withAuthoredMatchers); err != nil {
		return p, fmt.Errorf("readRuleProviders: %w", err)
	}

	if p.BaseYAML, err = readSetting(ctx, tx, configID, "base_yaml"); err != nil {
		return p, fmt.Errorf("readSetting: %w", err)
	}

	if p.InboundAliases, err = readInboundAliases(ctx, tx, configID); err != nil {
		return p, fmt.Errorf("readInboundAliases: %w", err)
	}

	return p, nil
}
