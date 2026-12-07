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
	return r.readVersionedProfile(ctx, `SELECT config_id,revision,personal FROM mihomo_user_versions WHERE user_id=?`, userID)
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

	reader := profileReader{db: tx}

	if p.Profile, err = reader.Profile(ctx, v.ID); err != nil {
		return p, v, fmt.Errorf("reader.Profile: %w", err)
	}

	if p.Rules, err = reader.Rules(ctx, v.ID); err != nil {
		return p, v, fmt.Errorf("reader.Rules: %w", err)
	}

	if p.Groups, err = reader.ProxyGroups(ctx, v.ID); err != nil {
		return p, v, fmt.Errorf("reader.ProxyGroups: %w", err)
	}

	if p.Providers, err = reader.RuleProviders(ctx, v.ID); err != nil {
		return p, v, fmt.Errorf("reader.RuleProviders: %w", err)
	}

	if p.BaseYAML, err = reader.Setting(ctx, v.ID, "base_yaml"); err != nil {
		return p, v, fmt.Errorf("reader.Setting: %w", err)
	}

	if p.InboundAliases, err = reader.InboundAliases(ctx, v.ID); err != nil {
		return p, v, fmt.Errorf("reader.InboundAliases: %w", err)
	}

	return p, v, nil
}
