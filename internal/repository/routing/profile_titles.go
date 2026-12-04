package routing

import (
	"context"
	"encoding/json"

	"github.com/postlog/subgen/internal/entity"
)

// ProfileTitles reads the base (key zero) and only the personal profiles on the requested page.
// An existing personal config with no profile row still overrides the base with an empty title.
func (r *Repository) ProfileTitles(ctx context.Context, kind entity.ConfigKind, ids []int64) (map[int64]string, error) {
	owners, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}

	rows, err := r.db.QueryContext(ctx, `SELECT COALESCE(c.user_id,0),COALESCE(p.title,'')
       FROM subscription_configs c LEFT JOIN mihomo_profile p ON p.config_id=c.id
       WHERE COALESCE(c.user_id,0) IN (SELECT value FROM json_each(?) UNION ALL SELECT 0) AND c.kind=?`, string(owners), kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	titles := make(map[int64]string)

	for rows.Next() {
		var (
			id    int64
			title string
		)
		if err := rows.Scan(&id, &title); err != nil {
			return nil, err
		}

		titles[id] = title
	}

	return titles, rows.Err()
}
