package routing

import (
	"context"
	"database/sql"

	"github.com/postlog/subgen/internal/mihomo"
)

// ProxyGroups returns the config's proxy-groups in order, each with its ordered
// members (typed PolicyRefs). Two queries (groups, then their members) are assembled
// in memory — the set is small.
func (r *Repository) ProxyGroups(ctx context.Context, configID int64) ([]mihomo.ProxyGroup, error) {
	return readProxyGroups(ctx, r.db, configID)
}

func readProxyGroups(ctx context.Context, db querier, configID int64) ([]mihomo.ProxyGroup, error) {
	rows, err := db.QueryContext(ctx,
		`SELECT id,position,name,type,url,interval,tolerance,lazy,hidden
		   FROM mihomo_proxy_groups WHERE config_id=? ORDER BY position`, configID)
	if err != nil {
		return nil, err
	}

	defer rows.Close()

	var groups []mihomo.ProxyGroup

	byID := map[int64]int{} // group id -> index in groups

	for rows.Next() {
		var (
			g         mihomo.ProxyGroup
			interval  sql.Null[int64]
			tolerance sql.Null[int64]
			lazy      sql.Null[int64]
			hidden    int
		)

		if err := rows.Scan(&g.ID, &g.Position, &g.Name, &g.Type, &g.URL, &interval, &tolerance, &lazy, &hidden); err != nil {
			return nil, err
		}

		g.Hidden = hidden != 0

		if interval.Valid {
			v := int(interval.V)
			g.Interval = &v
		}

		if tolerance.Valid {
			v := int(tolerance.V)
			g.Tolerance = &v
		}

		if lazy.Valid {
			b := lazy.V != 0
			g.Lazy = &b
		}

		byID[g.ID] = len(groups)
		groups = append(groups, g)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	if len(groups) == 0 {
		return groups, nil
	}

	if err := loadMembers(ctx, db, configID, groups, byID); err != nil {
		return nil, err
	}

	return groups, nil
}

// loadMembers attaches members to this config's groups (in position order).
func loadMembers(ctx context.Context, db querier, configID int64, groups []mihomo.ProxyGroup, byID map[int64]int) error {
	rows, err := db.QueryContext(ctx,
		`SELECT m.group_id,m.kind,m.inbound_id,m.ref_group_id,m.alias,m.is_default
		   FROM mihomo_proxy_group_members m
		   JOIN mihomo_proxy_groups g ON g.id=m.group_id
		  WHERE g.config_id=?
		  ORDER BY m.group_id,m.position`, configID)
	if err != nil {
		return err
	}

	defer rows.Close()

	for rows.Next() {
		var (
			groupID   int64
			kind      string
			inboundID sql.Null[int64]
			refGroup  sql.Null[int64]
			alias     string
			isDefault int
		)

		if err := rows.Scan(&groupID, &kind, &inboundID, &refGroup, &alias, &isDefault); err != nil {
			return err
		}

		idx, ok := byID[groupID]
		if !ok {
			continue // orphan member (shouldn't happen with the FK cascade)
		}

		member := policyRef(kind, inboundID, refGroup)
		member.Alias = alias
		member.Default = isDefault != 0
		groups[idx].Members = append(groups[idx].Members, member)
	}

	return rows.Err()
}
