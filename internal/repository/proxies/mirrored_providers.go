package proxies

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/postlog/subgen/internal/entity"
)

// ListMirroredProviders returns all external rule-providers with mirroring enabled across
// base and custom configs, ordered with the base config first.
func (r *Repository) ListMirroredProviders(ctx context.Context) ([]entity.MirroredProviderOption, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT p.config_id, c.user_id, u.name, p.name, p.url
		 FROM mihomo_rule_providers p
		 JOIN subscription_configs c ON c.id = p.config_id
		 LEFT JOIN users u ON u.id = c.user_id
		 WHERE p.source = 'external' AND p.mirror = 1
		 ORDER BY c.user_id IS NOT NULL, LOWER(COALESCE(u.name, '')), LOWER(p.name)`,
	)
	if err != nil {
		return nil, fmt.Errorf("query mirrored providers: %w", err)
	}

	defer rows.Close()

	var out []entity.MirroredProviderOption

	for rows.Next() {
		var (
			opt      entity.MirroredProviderOption
			userID   sql.NullInt64
			userName sql.NullString
		)

		if err := rows.Scan(&opt.ConfigID, &userID, &userName, &opt.Name, &opt.URL); err != nil {
			return nil, fmt.Errorf("scan mirrored provider: %w", err)
		}

		if userID.Valid {
			id := userID.Int64
			opt.UserID = &id
		}

		if userName.Valid {
			opt.UserName = userName.String
		}

		out = append(out, opt)
	}

	return out, rows.Err()
}
