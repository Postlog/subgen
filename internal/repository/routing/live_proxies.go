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

// InboundProxyAlias reports whether inboundID is targeted directly by at least one
// top-level routing rule in userID's effective mihomo config, returning its config-scoped
// alias (if any) in a single SQL query.
func (r *Repository) InboundProxyAlias(ctx context.Context, userID, inboundID int64) (string, bool, error) {
	var alias string

	err := r.db.QueryRowContext(ctx, `
 SELECT COALESCE(a.name, '')
 FROM users u
 LEFT JOIN subscription_configs custom ON COALESCE(custom.user_id, 0) = u.id AND custom.kind = 'mihomo'
 LEFT JOIN subscription_configs base ON COALESCE(base.user_id, 0) = 0 AND base.kind = 'mihomo'
 JOIN mihomo_routing_rules r
   ON r.config_id = COALESCE(custom.id, base.id, 0)
  AND r.parent_id IS NULL
  AND r.target_kind = 'inbound'
  AND r.inbound_id = ?
 LEFT JOIN mihomo_inbound_aliases a
   ON a.config_id = r.config_id
  AND a.inbound_id = ?
 WHERE u.id = ?
 LIMIT 1`, inboundID, inboundID, userID).Scan(&alias)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}

	if err != nil {
		return "", false, fmt.Errorf("db.QueryRowContext: %w", err)
	}

	return alias, true, nil
}
