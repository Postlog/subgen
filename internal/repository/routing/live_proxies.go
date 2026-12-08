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

// GroupForProxies loads one named proxy-group's ordered inbound members and the config's
// inbound aliases from userID's effective mihomo config in one read-only snapshot.
// Returns found=false when the group does not exist or has no inbound members.
func (r *Repository) GroupForProxies(ctx context.Context, userID int64, groupName string) (mihomo.ProxyGroup, map[int64]string, bool, error) {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return mihomo.ProxyGroup{}, nil, false, fmt.Errorf("db.BeginTx: %w", err)
	}
	defer tx.Rollback()

	var configID, groupID int64

	err = tx.QueryRowContext(ctx, `
 SELECT g.config_id, g.id
 FROM users u
 LEFT JOIN subscription_configs custom ON COALESCE(custom.user_id, 0) = u.id AND custom.kind = 'mihomo'
 LEFT JOIN subscription_configs base ON COALESCE(base.user_id, 0) = 0 AND base.kind = 'mihomo'
 JOIN mihomo_proxy_groups g
   ON g.config_id = COALESCE(custom.id, base.id, 0)
  AND g.name = ?
 WHERE u.id = ?`, groupName, userID).Scan(&configID, &groupID)
	if errors.Is(err, sql.ErrNoRows) {
		return mihomo.ProxyGroup{}, nil, false, nil
	}

	if err != nil {
		return mihomo.ProxyGroup{}, nil, false, fmt.Errorf("tx.QueryRowContext: %w", err)
	}

	rows, err := tx.QueryContext(ctx, `
 SELECT inbound_id, alias
 FROM mihomo_proxy_group_members
 WHERE group_id = ? AND kind = 'inbound' AND inbound_id IS NOT NULL
 ORDER BY position`, groupID)
	if err != nil {
		return mihomo.ProxyGroup{}, nil, false, fmt.Errorf("tx.QueryContext: %w", err)
	}
	defer rows.Close()

	var members []mihomo.PolicyRef

	for rows.Next() {
		var (
			inboundID int64
			alias     string
		)
		if err := rows.Scan(&inboundID, &alias); err != nil {
			return mihomo.ProxyGroup{}, nil, false, fmt.Errorf("rows.Scan: %w", err)
		}

		id := inboundID
		members = append(members, mihomo.PolicyRef{Kind: mihomo.PolicyInbound, InboundID: &id, Alias: alias})
	}

	if err := rows.Err(); err != nil {
		return mihomo.ProxyGroup{}, nil, false, err
	}

	if len(members) == 0 {
		return mihomo.ProxyGroup{}, nil, false, nil
	}

	aliases, err := readInboundAliases(ctx, tx, configID)
	if err != nil {
		return mihomo.ProxyGroup{}, nil, false, fmt.Errorf("readInboundAliases: %w", err)
	}

	return mihomo.ProxyGroup{ID: groupID, Name: groupName, Members: members}, aliases, true, nil
}

// InboundProxyAlias reports whether inboundID needs a live per-inbound proxy-provider
// (`/proxies/inbounds/{id}`) in userID's effective mihomo config, returning its
// config-scoped alias (if any) in a single SQL query.
//
// Per-inbound providers are generated in exactly two situations (matching
// render.inboundWrapperPool):
//  1. A top-level routing rule targets inboundID directly.
//  2. A mixed ordered proxy-group (fallback or relay) contains inboundID AND has at
//     least one inbound member positioned before a static member, so the renderer wraps
//     every inbound member of that group in a hidden `_inbound_<id>` selector to
//     preserve exact operator order.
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
   AND (
     EXISTS (
       SELECT 1
       FROM mihomo_routing_rules r
       WHERE r.config_id = COALESCE(custom.id, base.id, 0)
         AND r.parent_id IS NULL
         AND r.target_kind = 'inbound'
         AND r.inbound_id = ?
     )
     OR EXISTS (
       SELECT 1
       FROM mihomo_proxy_groups g
       JOIN mihomo_proxy_group_members m
         ON m.group_id = g.id
        AND m.kind = 'inbound'
        AND m.inbound_id = ?
       WHERE g.config_id = COALESCE(custom.id, base.id, 0)
         AND g.type IN ('fallback', 'relay')
         AND EXISTS (
           SELECT 1
           FROM mihomo_proxy_group_members m_in
           JOIN mihomo_proxy_group_members m_st
             ON m_st.group_id = g.id
            AND m_st.kind != 'inbound'
            AND m_in.position < m_st.position
           WHERE m_in.group_id = g.id
             AND m_in.kind = 'inbound'
         )
     )
   )
 LIMIT 1`, inboundID, userID, inboundID, inboundID).Scan(&alias)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}

	if err != nil {
		return "", false, fmt.Errorf("db.QueryRowContext: %w", err)
	}

	return alias, true, nil
}
