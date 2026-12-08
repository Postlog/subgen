package routing

import (
	"context"
	"database/sql"
	"errors"

	"github.com/postlog/subgen/internal/mihomo"
)

// Profile returns a config's subscription-profile knobs (title, filename, update
// interval). A config with no row yet yields a zero Profile — the caller substitutes
// defaults. Values are returned as stored; no default substitution happens here.
func (r *Repository) Profile(ctx context.Context, configID int64) (mihomo.Profile, error) {
	return readProfile(ctx, r.db, configID)
}

func readProfile(ctx context.Context, db querier, configID int64) (mihomo.Profile, error) {
	var p mihomo.Profile

	err := db.QueryRowContext(ctx,
		`SELECT title,filename,hide_global,block_unsupported_udp,update_interval,proxies_interval FROM mihomo_profile WHERE config_id=?`, configID).
		Scan(&p.Title, &p.Filename, &p.HideGlobal, &p.BlockUnsupportedUDP, &p.UpdateInterval, &p.ProxiesInterval)
	if errors.Is(err, sql.ErrNoRows) {
		return mihomo.Profile{}, nil
	}

	return p, err
}
