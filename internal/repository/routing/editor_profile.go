package routing

import (
	"context"
	"database/sql"
	"errors"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/mihomo"
)

// EditorProfile reads exactly the selected scope. A nil owner selects All.
func (r *Repository) EditorProfile(ctx context.Context, owner *int64) (mihomo.SubscriptionProfile, entity.ConfigVersion, error) {
	profile, version, err := r.readVersionedProfile(ctx, `SELECT id,revision,user_id IS NOT NULL
 FROM subscription_configs WHERE user_id IS ? AND kind='mihomo'`, owner, true)
	if errors.Is(err, sql.ErrNoRows) {
		return profile, version, nil
	}

	return profile, version, err
}
