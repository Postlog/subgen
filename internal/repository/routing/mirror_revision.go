package routing

import "context"

// MirrorRevision identifies committed changes that affect scoped or legacy mirror lookups.
func (r *Repository) MirrorRevision(ctx context.Context) (int64, error) {
	var revision int64

	err := r.db.QueryRowContext(ctx, `SELECT revision FROM mirror_catalog_revision WHERE id=1`).Scan(&revision)

	return revision, err
}
