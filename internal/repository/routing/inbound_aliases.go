package routing

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/postlog/subgen/internal/mihomo"
	"github.com/postlog/subgen/internal/repository/dberr"
)

func (r *Repository) InboundAliases(ctx context.Context, configID int64) (map[int64]string, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT inbound_id,name FROM mihomo_inbound_aliases WHERE config_id=?`, configID)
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
		if dberr.IsUniqueViolation(err) || dberr.IsForeignKeyViolation(err) {
			return mihomo.ErrInboundAliasInvalid
		}

		if err != nil {
			return err
		}
	}

	var conflict bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM mihomo_inbound_name_conflicts WHERE config_id=?)`, configID).Scan(&conflict); err != nil {
		return fmt.Errorf("tx.QueryRowContext: %w", err)
	}

	if conflict {
		return mihomo.ErrInboundAliasInvalid
	}

	rows, err := tx.QueryContext(ctx, `SELECT name FROM mihomo_inbound_aliases WHERE config_id=?`, configID)
	if err != nil {
		return fmt.Errorf("tx.QueryContext: %w", err)
	}
	defer rows.Close()

	reserved := map[string]bool{"GLOBAL": true}
	for _, kind := range mihomo.BuiltinPolicyKinds() {
		reserved[strings.ToUpper(string(kind))] = true
	}

	for _, g := range draft.Groups {
		reserved[g.Name] = true
	}

	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return fmt.Errorf("rows.Scan: %w", err)
		}

		if reserved[name] {
			return mihomo.ErrInboundAliasInvalid
		}
	}

	return rows.Err()
}
