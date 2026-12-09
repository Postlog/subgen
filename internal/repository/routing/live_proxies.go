package routing

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/postlog/subgen/internal/mihomo"
)

// EffectiveInboundAliases returns the config-scoped inbound aliases for userID's
// effective mihomo config (custom if present, else base) in a single SQL query.
func (r *Repository) EffectiveInboundAliases(ctx context.Context, userID int64) (map[int64]string, error) {
	rows, err := r.db.QueryContext(ctx, `
 SELECT a.inbound_id, a.name
 FROM users u
 LEFT JOIN subscription_configs custom ON COALESCE(custom.user_id, 0) = u.id AND custom.kind = 'mihomo'
 LEFT JOIN subscription_configs base ON COALESCE(base.user_id, 0) = 0 AND base.kind = 'mihomo'
 JOIN mihomo_inbound_aliases a ON a.config_id = COALESCE(custom.id, base.id, 0)
 WHERE u.id = ?`, userID)
	if err != nil {
		return nil, fmt.Errorf("db.QueryContext: %w", err)
	}
	defer rows.Close()

	aliases := make(map[int64]string)

	for rows.Next() {
		var (
			id   int64
			name string
		)
		if err := rows.Scan(&id, &name); err != nil {
			return nil, fmt.Errorf("rows.Scan: %w", err)
		}

		aliases[id] = name
	}

	return aliases, rows.Err()
}

// GroupForProxies loads one named proxy-group's ordered members and the config's
// inbound aliases from userID's effective mihomo config in one read-only snapshot.
// Returns found=false when the group does not exist or has no inbound members.
func (r *Repository) GroupForProxies(ctx context.Context, userID int64, groupName string) (mihomo.ProxyGroup, map[int64]string, bool, error) {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return mihomo.ProxyGroup{}, nil, false, fmt.Errorf("db.BeginTx: %w", err)
	}
	defer tx.Rollback()

	var (
		configID  int64
		groupID   int64
		groupType string
	)

	err = tx.QueryRowContext(ctx, `
 SELECT g.config_id, g.id, g.type
 FROM users u
 LEFT JOIN subscription_configs custom ON COALESCE(custom.user_id, 0) = u.id AND custom.kind = 'mihomo'
 LEFT JOIN subscription_configs base ON COALESCE(base.user_id, 0) = 0 AND base.kind = 'mihomo'
 JOIN mihomo_proxy_groups g
   ON g.config_id = COALESCE(custom.id, base.id, 0)
  AND g.name = ?
 WHERE u.id = ?`, groupName, userID).Scan(&configID, &groupID, &groupType)
	if errors.Is(err, sql.ErrNoRows) {
		return mihomo.ProxyGroup{}, nil, false, nil
	}

	if err != nil {
		return mihomo.ProxyGroup{}, nil, false, fmt.Errorf("tx.QueryRowContext: %w", err)
	}

	rows, err := tx.QueryContext(ctx, `
 SELECT kind, inbound_id, ref_group_id, alias
 FROM mihomo_proxy_group_members
 WHERE group_id = ?
 ORDER BY position`, groupID)
	if err != nil {
		return mihomo.ProxyGroup{}, nil, false, fmt.Errorf("tx.QueryContext: %w", err)
	}
	defer rows.Close()

	var members []mihomo.PolicyRef

	for rows.Next() {
		var (
			kind      string
			inboundID sql.NullInt64
			refGroup  sql.NullInt64
			alias     string
		)
		if err := rows.Scan(&kind, &inboundID, &refGroup, &alias); err != nil {
			return mihomo.ProxyGroup{}, nil, false, fmt.Errorf("rows.Scan: %w", err)
		}

		ref := mihomo.PolicyRef{Kind: mihomo.PolicyKind(kind), Alias: alias}

		if inboundID.Valid {
			id := inboundID.Int64
			ref.InboundID = &id
		}

		if refGroup.Valid {
			id := refGroup.Int64
			ref.GroupID = &id
		}

		members = append(members, ref)
	}

	if err := rows.Err(); err != nil {
		return mihomo.ProxyGroup{}, nil, false, err
	}

	group := mihomo.ProxyGroup{
		ID:      groupID,
		Name:    groupName,
		Type:    mihomo.ProxyGroupType(groupType),
		Members: members,
	}
	if _, providerRefs := group.SplitMembers(); len(providerRefs) == 0 {
		return mihomo.ProxyGroup{}, nil, false, nil
	}

	aliases, err := readInboundAliases(ctx, tx, configID)
	if err != nil {
		return mihomo.ProxyGroup{}, nil, false, fmt.Errorf("readInboundAliases: %w", err)
	}

	return group, aliases, true, nil
}

// InboundProxyAlias reports whether inboundID is referenced directly by a top-level
// routing rule in userID's effective mihomo config, and returns its config-scoped
// alias if set. Proxy-groups never use per-inbound providers.
func (r *Repository) InboundProxyAlias(ctx context.Context, userID, inboundID int64) (string, bool, error) {
	var alias string

	err := r.db.QueryRowContext(ctx, `
 SELECT COALESCE(a.name, '')
 FROM users u
 LEFT JOIN subscription_configs custom ON COALESCE(custom.user_id, 0) = u.id AND custom.kind = 'mihomo'
 LEFT JOIN subscription_configs base ON COALESCE(base.user_id, 0) = 0 AND base.kind = 'mihomo'
 LEFT JOIN mihomo_inbound_aliases a
   ON a.config_id = COALESCE(custom.id, base.id, 0)
  AND a.inbound_id = ?
 WHERE u.id = ?
   AND EXISTS (
     SELECT 1
     FROM mihomo_routing_rules r
     WHERE r.config_id = COALESCE(custom.id, base.id, 0)
       AND r.parent_id IS NULL
       AND r.target_kind = 'inbound'
       AND r.inbound_id = ?
   )
 LIMIT 1`, inboundID, userID, inboundID).Scan(&alias)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}

	if err != nil {
		return "", false, fmt.Errorf("db.QueryRowContext: %w", err)
	}

	return alias, true, nil
}
