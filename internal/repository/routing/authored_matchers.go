package routing

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/postlog/subgen/internal/mihomo"
	"github.com/postlog/subgen/internal/utils"
)

// AuthoredRuleProviderMatchers returns the matcher tree of the named authored
// rule-provider from userID's effective mihomo config (custom if present, else base).
// External providers and missing names return found=false. Runs in two narrow queries
// inside one read-only snapshot without loading unrelated config tables.
func (r *Repository) AuthoredRuleProviderMatchers(ctx context.Context, userID int64, name string) ([]mihomo.RoutingRule, bool, error) {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, false, fmt.Errorf("db.BeginTx: %w", err)
	}
	defer tx.Rollback()

	var providerID int64

	err = tx.QueryRowContext(ctx, `
 SELECT rp.id
 FROM users u
 LEFT JOIN subscription_configs custom ON COALESCE(custom.user_id, 0) = u.id AND custom.kind = 'mihomo'
 LEFT JOIN subscription_configs base ON COALESCE(base.user_id, 0) = 0 AND base.kind = 'mihomo'
 JOIN mihomo_rule_providers rp
   ON rp.config_id = COALESCE(custom.id, base.id, 0)
  AND rp.name = ?
  AND rp.source = 'authored'
 WHERE u.id = ?`, name, userID).Scan(&providerID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}

	if err != nil {
		return nil, false, fmt.Errorf("tx.QueryRowContext: %w", err)
	}

	rows, err := tx.QueryContext(ctx,
		`SELECT id,provider_id,parent_id,position,type,value,no_resolve FROM mihomo_authored_matchers WHERE provider_id=? ORDER BY provider_id, parent_id, position`,
		providerID)
	if err != nil {
		return nil, false, fmt.Errorf("tx.QueryContext: %w", err)
	}

	defer rows.Close()

	byProvider, err := scanAuthoredMatchers(rows)
	if err != nil {
		return nil, false, err
	}

	return byProvider[providerID], true, nil
}

// attachAuthoredMatchers loads the matcher trees of all authored providers in provs in a
// single query and populates RuleProvider.Matchers in place. External providers are left
// untouched.
func attachAuthoredMatchers(ctx context.Context, db querier, provs []mihomo.RuleProvider) error {
	ids := make([]any, 0, len(provs))
	idx := make(map[int64]int, len(provs))

	for i := range provs {
		if provs[i].Source == mihomo.RuleProviderAuthored {
			ids = append(ids, provs[i].ID)
			idx[provs[i].ID] = i
		}
	}

	if len(ids) == 0 {
		return nil
	}

	placeholders := strings.Repeat("?,", len(ids)-1) + "?"

	// placeholders is a constant run of "?" marks and every id is a bound parameter.
	query := `SELECT id,provider_id,parent_id,position,type,value,no_resolve FROM mihomo_authored_matchers WHERE provider_id IN (` + placeholders + `) ORDER BY provider_id, parent_id, position` //nolint:gosec // placeholders constant; ids parameterized

	rows, err := db.QueryContext(ctx, query, ids...)
	if err != nil {
		return err
	}

	defer rows.Close()

	byProvider, err := scanAuthoredMatchers(rows)
	if err != nil {
		return err
	}

	for provID, matchers := range byProvider {
		provs[idx[provID]].Matchers = matchers
	}

	return nil
}

// scanAuthoredMatchers reconstructs per-provider matcher trees from rows ordered by
// (provider_id, parent_id, position).
func scanAuthoredMatchers(rows *sql.Rows) (map[int64][]mihomo.RoutingRule, error) {
	type node struct {
		rule     mihomo.RoutingRule
		children []*node
	}

	type link struct {
		id       int64
		provider int64
		parent   sql.Null[int64]
	}

	nodes := map[int64]*node{}

	var links []link

	for rows.Next() {
		var (
			m         mihomo.RoutingRule
			provID    int64
			parent    sql.Null[int64]
			value     sql.Null[string]
			noResolve int
		)

		if err := rows.Scan(&m.ID, &provID, &parent, &m.Position, &m.Type, &value, &noResolve); err != nil {
			return nil, err
		}

		if value.Valid {
			v := value.V
			m.Value = &v
		}

		if noResolve != 0 {
			t := true
			m.NoResolve = &t
		}

		nodes[m.ID] = &node{rule: m}
		links = append(links, link{id: m.ID, provider: provID, parent: parent})
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	roots := map[int64][]*node{}

	for _, l := range links {
		n := nodes[l.id]
		if l.parent.Valid {
			if p, ok := nodes[l.parent.V]; ok {
				p.children = append(p.children, n)
			}

			continue
		}

		roots[l.provider] = append(roots[l.provider], n)
	}

	var freeze func(n *node) mihomo.RoutingRule

	freeze = func(n *node) mihomo.RoutingRule {
		out := n.rule
		for _, ch := range n.children {
			out.Children = append(out.Children, freeze(ch))
		}

		return out
	}

	out := make(map[int64][]mihomo.RoutingRule, len(roots))
	for provID, rs := range roots {
		matchers := make([]mihomo.RoutingRule, 0, len(rs))
		for _, root := range rs {
			matchers = append(matchers, freeze(root))
		}

		out[provID] = matchers
	}

	return out, nil
}

// insertAuthoredMatchers inserts every authored provider's matcher tree into
// mihomo_authored_matchers in batched INSERTs, pre-assigning ids from MAX(id) so
// nested children's parent_id values are known up front without per-row round-trips.
func insertAuthoredMatchers(ctx context.Context, tx *sql.Tx, providers []mihomo.RuleProvider, providerID []int64) error {
	hasAuthored := false

	for _, rp := range providers {
		if rp.Source == mihomo.RuleProviderAuthored && len(rp.Matchers) > 0 {
			hasAuthored = true
			break
		}
	}

	if !hasAuthored {
		return nil
	}

	base, err := maxAuthoredMatcherID(ctx, tx)
	if err != nil {
		return err
	}

	var rows [][]any

	next := base

	var build func(rs []mihomo.RoutingRule, provID int64, parentID any)

	build = func(rs []mihomo.RoutingRule, provID int64, parentID any) {
		for pos, m := range rs {
			next++
			id := next

			noResolve := 0
			if m.NoResolve != nil && *m.NoResolve {
				noResolve = 1
			}

			rows = append(rows, []any{id, provID, parentID, pos, m.Type, utils.DereferenceOrNil(m.Value), noResolve})

			if m.Type.IsLogical() {
				build(m.Children, provID, id)
			}
		}
	}

	for i, rp := range providers {
		if rp.Source == mihomo.RuleProviderAuthored {
			build(rp.Matchers, providerID[i], nil)
		}
	}

	return batchInsert(ctx, tx, "mihomo_authored_matchers",
		[]string{"id", "provider_id", "parent_id", "position", "type", "value", "no_resolve"}, rows)
}

func maxAuthoredMatcherID(ctx context.Context, tx *sql.Tx) (int64, error) {
	var maxID int64

	err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(id), 0) FROM mihomo_authored_matchers`).Scan(&maxID)

	return maxID, err
}
