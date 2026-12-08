package status

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/postlog/subgen/internal/entity"
)

// Summary returns aggregate entity counts, revisions, and the latest applied migration name.
func (r *Repository) Summary(ctx context.Context) (entity.ServiceStatus, error) {
	var out entity.ServiceStatus

	queries := []struct {
		name string
		sql  string
		dest *int
	}{
		{name: "nodes", sql: `SELECT COUNT(*) FROM nodes`, dest: &out.NodesCount},
		{name: "inbounds", sql: `SELECT COUNT(*) FROM node_inbounds`, dest: &out.InboundsCount},
		{name: "users", sql: `SELECT COUNT(*) FROM users`, dest: &out.UsersCount},
		{name: "custom_configs", sql: `SELECT COUNT(*) FROM subscription_configs WHERE user_id IS NOT NULL`, dest: &out.CustomConfigsCount},
		{name: "mirrored_providers", sql: `SELECT COUNT(*) FROM mihomo_rule_providers WHERE mirror = 1`, dest: &out.MirroredProviders},
	}

	for _, q := range queries {
		if err := r.db.QueryRowContext(ctx, q.sql).Scan(q.dest); err != nil {
			return entity.ServiceStatus{}, fmt.Errorf("status.Summary %s: %w", q.name, err)
		}
	}

	if err := r.db.QueryRowContext(ctx, `SELECT revision FROM mirror_catalog_revision WHERE id = 1`).Scan(&out.MirrorCatalogRevision); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return entity.ServiceStatus{}, fmt.Errorf("status.Summary mirror_catalog_revision: %w", err)
	}

	if err := r.db.QueryRowContext(
		ctx,
		`SELECT revision FROM subscription_configs WHERE user_id IS NULL AND kind = ?`,
		entity.ConfigKindMihomo,
	).Scan(&out.BaseMihomoRevision); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return entity.ServiceStatus{}, fmt.Errorf("status.Summary base_mihomo_revision: %w", err)
	}

	if err := r.db.QueryRowContext(ctx, `SELECT name FROM schema_migrations ORDER BY name DESC LIMIT 1`).Scan(&out.LastMigration); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return entity.ServiceStatus{}, fmt.Errorf("status.Summary last_migration: %w", err)
	}

	return out, nil
}
