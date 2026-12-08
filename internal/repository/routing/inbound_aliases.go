package routing

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/postlog/subgen/internal/mihomo"
	"github.com/postlog/subgen/internal/repository/dberr"
)

func (r *Repository) InboundAliases(ctx context.Context, configID int64) (map[int64]string, error) {
	return readInboundAliases(ctx, r.db, configID)
}

func readInboundAliases(ctx context.Context, db querier, configID int64) (map[int64]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT inbound_id,name FROM mihomo_inbound_aliases WHERE config_id=?`, configID)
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

func saveInboundAliases(ctx context.Context, tx *sql.Tx, configID int64, draft mihomo.ConfigDraft) error {
	if draft.InboundAliases != nil {
		if _, err := tx.ExecContext(ctx, `DELETE FROM mihomo_inbound_aliases WHERE config_id=?`, configID); err != nil {
			return fmt.Errorf("tx.ExecContext: %w", err)
		}

		aliases := make([][]any, 0, len(draft.InboundAliases))
		for id, name := range draft.InboundAliases {
			aliases = append(aliases, []any{configID, id, name})
		}

		err := batchInsert(ctx, tx, "mihomo_inbound_aliases", []string{"config_id", "inbound_id", "name"}, aliases)
		if dberr.IsForeignKeyViolation(err) {
			return mihomo.ErrInboundAliasRef
		}

		if dberr.IsUniqueViolation(err) {
			seen := make(map[string]bool, len(aliases))
			for _, name := range draft.InboundAliases {
				if seen[name] {
					return mihomo.AliasConflict{Name: name, Err: mihomo.ErrAliasProxyConflict}
				}

				seen[name] = true
			}
		}

		if err != nil {
			return err
		}
	}

	if err := validateMemberAliasNames(ctx, tx, configID, draft.Groups); err != nil {
		return err
	}

	// An alias can also mask another inbound that still uses its fleet name.
	rows, err := tx.QueryContext(ctx, `SELECT a.name, EXISTS (
       SELECT 1 FROM node_inbounds n
       WHERE n.name=a.name AND n.id<>a.inbound_id AND NOT EXISTS (
         SELECT 1 FROM mihomo_inbound_aliases other WHERE other.config_id=a.config_id AND other.inbound_id=n.id
       )
     ) FROM mihomo_inbound_aliases a WHERE a.config_id=? ORDER BY a.inbound_id`, configID)
	if err != nil {
		return fmt.Errorf("tx.QueryContext: %w", err)
	}
	defer rows.Close()

	groupNames := make(map[string]bool, len(draft.Groups))
	for _, g := range draft.Groups {
		groupNames[g.Name] = true
	}

	for rows.Next() {
		var (
			name         string
			masksInbound bool
		)
		if err := rows.Scan(&name, &masksInbound); err != nil {
			return fmt.Errorf("rows.Scan: %w", err)
		}

		if masksInbound {
			return mihomo.AliasConflict{Name: name, Err: mihomo.ErrAliasProxyConflict}
		}

		if groupNames[name] {
			return mihomo.AliasConflict{Name: name, Err: mihomo.ErrAliasGroupConflict}
		}

		if mihomo.IsReservedPolicyName(name) {
			return mihomo.AliasConflict{Name: name, Err: mihomo.ErrAliasReserved}
		}
	}

	if err := rows.Err(); err != nil {
		return err
	}

	// Ensure no group name collides with an unaliased inbound's fleet name.
	if len(groupNames) > 0 {
		inRows, err := tx.QueryContext(ctx, `SELECT n.name FROM node_inbounds n
			WHERE NOT EXISTS (
				SELECT 1 FROM mihomo_inbound_aliases a WHERE a.config_id=? AND a.inbound_id=n.id
			) ORDER BY n.id`, configID)
		if err != nil {
			return fmt.Errorf("tx.QueryContext: %w", err)
		}
		defer inRows.Close()

		for inRows.Next() {
			var name string
			if err := inRows.Scan(&name); err != nil {
				return fmt.Errorf("inRows.Scan: %w", err)
			}

			if groupNames[name] {
				return mihomo.AliasConflict{Name: name, Err: mihomo.ErrAliasGroupConflict}
			}
		}

		if err := inRows.Err(); err != nil {
			return err
		}
	}

	return nil
}

func validateMemberAliasNames(ctx context.Context, tx *sql.Tx, configID int64, groups []mihomo.GroupDraft) error {
	used := make(map[string]bool, len(groups))
	for _, g := range groups {
		used[g.Name] = true
	}

	hasAlias := false

	for _, g := range groups {
		for _, m := range g.Members {
			if m.Alias == "" {
				continue
			}

			hasAlias = true

			if mihomo.IsReservedPolicyName(m.Alias) || used[m.Alias] {
				return mihomo.AliasConflict{Name: m.Alias, Err: mihomo.ErrMemberAliasConflict}
			}

			used[m.Alias] = true
		}
	}

	if !hasAlias {
		return nil
	}

	var name string

	err := tx.QueryRowContext(ctx, `SELECT m.alias FROM mihomo_proxy_group_members m
		JOIN mihomo_proxy_groups g ON g.id=m.group_id
		WHERE g.config_id=? AND m.alias<>'' AND m.alias IN (
			SELECT COALESCE(a.name,n.name) FROM node_inbounds n
			LEFT JOIN mihomo_inbound_aliases a ON a.inbound_id=n.id AND a.config_id=?
		) LIMIT 1`, configID, configID).Scan(&name)
	switch err {
	case sql.ErrNoRows:
		return nil
	case nil:
		return mihomo.AliasConflict{Name: name, Err: mihomo.ErrMemberAliasConflict}
	default:
		return fmt.Errorf("tx.QueryRowContext: %w", err)
	}
}
