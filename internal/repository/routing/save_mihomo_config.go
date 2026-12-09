package routing

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/mihomo"
	"github.com/postlog/subgen/internal/repository/dberr"
	"github.com/postlog/subgen/internal/utils"
)

// SaveMihomoConfig atomically replaces one config's proxy-groups, routing rules,
// rule-providers, base_yaml setting and profile row in a single transaction
// (all-or-nothing). Only rows scoped to configID are touched — other configs are
// untouched.
//
// The input is a ConfigDraft: group and provider references are carried as array
// INDICES (PolicyRef.GroupIdx into draft.Groups; RuleDraft.ProviderIdx into
// draft.Providers), because the persisted ids are assigned here. Inbound refs use the
// real node_inbounds.id. Groups and providers are inserted first (one batched INSERT
// each), then their ids are read back in order so the member/rule references resolve.
func (r *Repository) SaveMihomoConfig(ctx context.Context, configID int64, draft mihomo.ConfigDraft) error {
	_, _, err := r.SaveMihomoConfigIfRevision(ctx, configID, nil, draft)
	return err
}

// SaveMihomoConfigIfRevision atomically replaces one config's content when expectedRevision
// is nil or matches the stored subscription_configs.revision. On a mismatch it rolls back
// and returns (currentRevision, false, entity.ErrRevisionMismatch).
func (r *Repository) SaveMihomoConfigIfRevision(ctx context.Context, configID int64, expectedRevision *int64, draft mihomo.ConfigDraft) (int64, bool, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, false, err
	}

	defer tx.Rollback()

	var currentRev int64
	if err := tx.QueryRowContext(ctx, `SELECT revision FROM subscription_configs WHERE id=?`, configID).Scan(&currentRev); err != nil {
		return 0, false, err
	}

	if expectedRevision != nil && currentRev != *expectedRevision {
		return currentRev, false, entity.ErrRevisionMismatch
	}

	// Drop this config's rows in FK order: rules reference groups/inbounds/providers,
	// so go first; members have no config_id — scope them via their group.
	for _, stmt := range []string{
		`DELETE FROM mihomo_routing_rules WHERE config_id=?`,
		`DELETE FROM mihomo_proxy_group_members WHERE group_id IN (SELECT id FROM mihomo_proxy_groups WHERE config_id=?)`,
		`DELETE FROM mihomo_proxy_groups WHERE config_id=?`,
		`DELETE FROM mihomo_rule_providers WHERE config_id=?`,
	} {
		if _, err := tx.ExecContext(ctx, stmt, configID); err != nil {
			return 0, false, err
		}
	}

	// Groups first; read the assigned ids back in position order so member/rule group
	// references (carried as indices) resolve to the persisted id.
	groupRows := make([][]any, len(draft.Groups))
	for i, g := range draft.Groups {
		groupRows[i] = []any{
			configID, i, g.Name, g.Type, g.URL,
			utils.DereferenceOrNil(g.Interval), utils.DereferenceOrNil(g.Tolerance), boolIntPtr(g.Lazy), boolInt(g.Hidden),
		}
	}

	if err := batchInsert(ctx, tx, "mihomo_proxy_groups",
		[]string{"config_id", "position", "name", "type", "url", "interval", "tolerance", "lazy", "hidden"}, groupRows); err != nil {
		return 0, false, err
	}

	groupID, err := readIDs(ctx, tx, `SELECT id FROM mihomo_proxy_groups WHERE config_id=? ORDER BY position`, configID)
	if err != nil {
		return 0, false, err
	}

	// Providers before rules; read ids back (id order = insert order = draft order) so a
	// RULE-SET rule's ProviderIdx resolves to provider_id.
	providerRows := make([][]any, len(draft.Providers))
	for i, rp := range draft.Providers {
		src := rp.Source
		if src == "" {
			src = mihomo.RuleProviderExternal
		}

		providerRows[i] = []any{configID, rp.Name, string(src), rp.Behavior, rp.Format, boolInt(rp.Mirror), rp.URL, rp.Interval, rp.MirrorInterval}
	}

	if err := batchInsert(ctx, tx, "mihomo_rule_providers",
		[]string{"config_id", "name", "source", "behavior", "format", "mirror", "url", "interval", "mirror_interval"}, providerRows); err != nil {
		// Groups are pre-validated in-memory, so a uniqueness violation here is the
		// rule-provider UNIQUE(config_id,name). Translate from the constraint, no pre-check.
		if dberr.IsUniqueViolation(err) {
			return 0, false, entity.ErrRuleProviderNameTaken
		}

		return 0, false, err
	}

	providerID, err := readIDs(ctx, tx, `SELECT id FROM mihomo_rule_providers WHERE config_id=? ORDER BY id`, configID)
	if err != nil {
		return 0, false, err
	}

	if err := insertAuthoredMatchers(ctx, tx, draft.Providers, providerID); err != nil {
		return 0, false, err
	}

	// Members (across all groups), refs resolved to columns.
	var memberRows [][]any

	for i, g := range draft.Groups {
		for j, m := range g.Members {
			inbound, group, err := refColumns(m, groupID)
			if err != nil {
				return 0, false, err
			}

			memberRows = append(memberRows, []any{groupID[i], j, m.Kind, inbound, group, m.Alias, boolInt(m.Default)})
		}
	}

	if err := batchInsert(ctx, tx, "mihomo_proxy_group_members",
		[]string{"group_id", "position", "kind", "inbound_id", "ref_group_id", "alias", "is_default"}, memberRows); err != nil {
		return 0, false, err
	}

	// Rules are recursive (a logical rule's sub-rules in the same table via parent_id);
	// insert the whole tree in one batch. The DELETE above removed the whole config's rules
	// (top-level + sub-rules all carry config_id), so no separate cleanup is needed.
	if err := insertRules(ctx, tx, configID, draft.Rules, groupID, providerID); err != nil {
		return 0, false, err
	}

	if _, err := tx.ExecContext(ctx,
		`INSERT INTO mihomo_settings(config_id,key,value) VALUES(?,'base_yaml',?)
		 ON CONFLICT(config_id,key) DO UPDATE SET value=excluded.value`, configID, draft.BaseYAML); err != nil {
		return 0, false, err
	}

	if _, err := tx.ExecContext(ctx,
		`INSERT INTO mihomo_profile(config_id,title,filename,hide_global,block_unsupported_udp,update_interval,proxies_interval) VALUES(?,?,?,?,?,?,?)
		 ON CONFLICT(config_id) DO UPDATE SET
		   title=excluded.title, filename=excluded.filename, hide_global=excluded.hide_global, block_unsupported_udp=excluded.block_unsupported_udp, update_interval=excluded.update_interval, proxies_interval=excluded.proxies_interval`,
		configID, draft.Profile.Title, draft.Profile.Filename, draft.Profile.HideGlobal, draft.Profile.BlockUnsupportedUDP, draft.Profile.UpdateInterval, draft.Profile.ProxiesInterval); err != nil {
		return 0, false, err
	}

	if err := saveInboundAliases(ctx, tx, configID, draft); err != nil {
		return 0, false, err
	}

	if err := syncProviderProxies(ctx, tx, configID, draft.Providers); err != nil {
		return 0, false, err
	}

	// Fingerprint only what affects the rendered /sub YAML (excluding live-delivered
	// authored matchers, inbound aliases, and per-inbound group member details) so
	// repeated saves and live-only edits keep the subscription revision unchanged.
	digest, err := subscriptionDraftDigest(draft)
	if err != nil {
		return 0, false, fmt.Errorf("subscriptionDraftDigest: %w", err)
	}

	res, err := tx.ExecContext(ctx, `UPDATE subscription_configs
 SET revision=revision+1, draft_digest=? WHERE id=? AND draft_digest IS NOT ?`, digest[:], configID, digest[:])
	if err != nil {
		return 0, false, fmt.Errorf("tx.ExecContext: %w", err)
	}

	affected, err := res.RowsAffected()
	if err != nil {
		return 0, false, fmt.Errorf("res.RowsAffected: %w", err)
	}

	newRev := currentRev

	changed := affected > 0
	if changed {
		newRev = currentRev + 1
	}

	if err := tx.Commit(); err != nil {
		return 0, false, err
	}

	return newRev, changed, nil
}

// subscriptionDraftDigest fingerprints the portions of draft that change the main
// /sub/{kind}/{token} YAML. Live-delivered inputs (authored rule-provider matchers,
// inbound aliases, and inbound member lists/aliases inside groups whose main YAML
// structure does not depend on individual inbound IDs) are excluded so editing them does
// not mark subscribed clients outdated. Mixed ordered groups (select/fallback/relay with
// an inbound preceding a static member) render per-inbound wrapper references directly
// into the main YAML's proxies: list, so their full ordered member list IS included
// (including effective display names for select wrappers).
func subscriptionDraftDigest(draft mihomo.ConfigDraft) ([32]byte, error) {
	type groupDigest struct {
		Name           string
		Type           mihomo.ProxyGroupType
		URL            string
		Interval       *int
		Tolerance      *int
		Lazy           *bool
		Hidden         bool
		Static         []mihomo.RefDraft
		HasInbound     bool
		OrderedMembers []mihomo.RefDraft
		Default        *mihomo.RefDraft
	}

	groups := make([]groupDigest, len(draft.Groups))
	for i, g := range draft.Groups {
		gd := groupDigest{
			Name: g.Name, Type: g.Type, URL: g.URL,
			Interval: g.Interval, Tolerance: g.Tolerance, Lazy: g.Lazy, Hidden: g.Hidden,
		}

		// Mirror render.needsOrderedInboundWrappers: an inbound before a static member in
		// select/fallback/relay emits individual wrapper names in proxies:, changing main YAML.
		orderedWrapped := false
		seenInbound := false

		for _, m := range g.Members {
			if m.Default {
				def := m
				gd.Default = &def
			}

			if m.Kind == mihomo.PolicyInbound {
				gd.HasInbound = true
				seenInbound = true

				continue
			}

			if g.Type.PreservesMemberOrder() && seenInbound {
				orderedWrapped = true
			}

			gd.Static = append(gd.Static, m)
		}

		if orderedWrapped {
			gd.OrderedMembers = make([]mihomo.RefDraft, len(g.Members))
			for j, m := range g.Members {
				if m.Kind == mihomo.PolicyInbound {
					if g.Type.UsesNamedInboundWrappers() {
						// Named wrappers embed the member's effective display name
						// (member alias > inbound alias > node inbound name) directly
						// in the main YAML, so renaming either alias MUST bump revision.
						if m.Alias == "" && m.InboundID != nil {
							m.Alias = draft.InboundAliases[*m.InboundID]
						}
					} else {
						// Anonymous `_inbound_<id>` wrappers (fallback/relay) do not
						// embed display names in the main YAML, so alias edits stay
						// revision-neutral.
						m.Alias = ""
					}
				}

				gd.OrderedMembers[j] = m
			}
		}

		groups[i] = gd
	}

	var provs []mihomo.RuleProvider
	if len(draft.Providers) > 0 {
		provs = make([]mihomo.RuleProvider, len(draft.Providers))
		copy(provs, draft.Providers)

		for i := range provs {
			if provs[i].Source == mihomo.RuleProviderAuthored {
				provs[i].Matchers = nil
			}
		}
	}

	payload := struct {
		Groups    []groupDigest
		Rules     []mihomo.RuleDraft
		Providers []mihomo.RuleProvider
		BaseYAML  string
		Profile   mihomo.Profile
	}{
		Groups:    groups,
		Rules:     draft.Rules,
		Providers: provs,
		BaseYAML:  draft.BaseYAML,
		Profile:   draft.Profile,
	}

	encoded, err := json.Marshal(payload)
	if err != nil {
		return [32]byte{}, fmt.Errorf("json.Marshal: %w", err)
	}

	return sha256.Sum256(encoded), nil
}

// syncProviderProxies updates outbound_proxy_rule_providers for mirrored external
// providers whose ProxyIDs slice was explicitly sent (non-nil), drops bindings for
// non-mirrored/authored providers, and prunes bindings for removed provider names.
func syncProviderProxies(ctx context.Context, tx *sql.Tx, configID int64, providers []mihomo.RuleProvider) error {
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM outbound_proxy_rule_providers
		 WHERE config_id = ?
		   AND NOT EXISTS (
		     SELECT 1 FROM mihomo_rule_providers p
		     WHERE p.config_id = outbound_proxy_rule_providers.config_id
		       AND p.name = outbound_proxy_rule_providers.provider_name
		       AND p.source = 'external'
		       AND p.mirror = 1
		   )`,
		configID,
	); err != nil {
		return fmt.Errorf("prune provider proxies: %w", err)
	}

	for _, p := range providers {
		if p.Source != mihomo.RuleProviderExternal || !p.Mirror || p.ProxyIDs == nil {
			continue
		}

		if _, err := tx.ExecContext(ctx,
			`DELETE FROM outbound_proxy_rule_providers WHERE config_id = ? AND provider_name = ?`,
			configID, p.Name,
		); err != nil {
			return fmt.Errorf("clear provider proxies %s: %w", p.Name, err)
		}

		seen := make(map[int64]struct{}, len(p.ProxyIDs))
		for _, proxyID := range p.ProxyIDs {
			if proxyID <= 0 {
				continue
			}

			if _, dup := seen[proxyID]; dup {
				continue
			}

			seen[proxyID] = struct{}{}

			res, err := tx.ExecContext(ctx,
				`INSERT INTO outbound_proxy_rule_providers(proxy_id, config_id, provider_name)
				 SELECT id, ?, ? FROM outbound_proxies WHERE id = ?`,
				configID, p.Name, proxyID,
			)
			if err != nil {
				return fmt.Errorf("bind proxy %d to provider %s: %w", proxyID, p.Name, err)
			}

			if rows, _ := res.RowsAffected(); rows == 0 {
				return entity.ErrProxyNotFound
			}
		}
	}

	return nil
}

// insertRules inserts the whole rule tree (top-level rules + their logical sub-rules, all
// in the same table via parent_id) in ONE batched INSERT. The tree is walked in memory to
// build the rows; each node's id is pre-assigned from the table's current MAX(id), so a
// sub-rule's parent_id is known up front without a per-row round-trip. Pre-assigned ids
// are safe because every insert into mihomo_routing_rules is an explicit-id batch like
// this one (save + clone) — there are no auto-increment inserts, so MAX(id)+k always stays
// above existing rows and never collides. A top-level rule's Target resolves to
// (target_kind, inbound_id, target_group_id); a sub-rule has none (NULL). A RULE-SET's
// ProviderIdx resolves to provider_id; children exist only for a logical rule.
func insertRules(ctx context.Context, tx *sql.Tx, configID int64, rules []mihomo.RuleDraft, groupID, providerID []int64) error {
	base, err := maxRuleID(ctx, tx)
	if err != nil {
		return err
	}

	var rows [][]any

	next := base

	var build func(rs []mihomo.RuleDraft, parentID any) error

	build = func(rs []mihomo.RuleDraft, parentID any) error {
		for pos, r := range rs {
			var inbound, group, kind any

			if r.Target != nil {
				ib, gp, err := refColumns(*r.Target, groupID)
				if err != nil {
					return err
				}

				inbound, group, kind = ib, gp, string(r.Target.Kind)
			}

			provider, err := providerColumn(r.ProviderIdx, providerID)
			if err != nil {
				return err
			}

			next++
			id := next

			rows = append(rows, []any{
				id, configID, parentID, pos, r.Type, utils.DereferenceOrNil(r.Value), provider,
				boolInt(r.NoResolve != nil && *r.NoResolve), kind, inbound, group,
			})

			if r.Type.IsLogical() {
				if err := build(r.Children, id); err != nil {
					return err
				}
			}
		}

		return nil
	}

	if err := build(rules, nil); err != nil {
		return err
	}

	return batchInsert(ctx, tx, "mihomo_routing_rules",
		[]string{"id", "config_id", "parent_id", "position", "type", "value", "provider_id", "no_resolve", "target_kind", "inbound_id", "target_group_id"},
		rows)
}

// maxRuleID returns the current MAX(id) of mihomo_routing_rules (0 when empty) — the base
// for pre-assigning ids to a freshly-inserted rule tree (see insertRules / cloneRules).
func maxRuleID(ctx context.Context, tx *sql.Tx) (int64, error) {
	var maxID int64

	err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(id), 0) FROM mihomo_routing_rules`).Scan(&maxID)

	return maxID, err
}

// maxSQLiteVars stays safely under SQLITE_MAX_VARIABLE_NUMBER (32766) when chunking
// multi-row INSERT batches (e.g. large authored rule-provider matcher lists).
const maxSQLiteVars = 30000

// batchInsert inserts rows into table(cols) in multi-row INSERT statements, chunked so
// the placeholder count never exceeds maxSQLiteVars. An empty rows slice is a no-op;
// each row must hold len(cols) values.
func batchInsert(ctx context.Context, tx *sql.Tx, table string, cols []string, rows [][]any) error {
	if len(rows) == 0 {
		return nil
	}

	chunkSize := max(1, maxSQLiteVars/len(cols))
	tuple := "(" + strings.Repeat("?,", len(cols)-1) + "?)"
	prefix := "INSERT INTO " + table + "(" + strings.Join(cols, ",") + ") VALUES "

	for start := 0; start < len(rows); start += chunkSize {
		chunk := rows[start:min(start+chunkSize, len(rows))]
		tuples := strings.Repeat(tuple+",", len(chunk)-1) + tuple

		// Grow by append rather than pre-sizing to len(chunk)*len(cols): CodeQL flags
		// the multiplication as a possible overflow.
		var args []any
		for _, row := range chunk {
			args = append(args, row...)
		}

		// table/cols are package-internal constants (never user input) and every value
		// is a bound parameter, so the concatenation is safe.
		query := prefix + tuples //nolint:gosec // table/cols constant; values parameterized

		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return err
		}
	}

	return nil
}

// readIDs runs a single id-selecting query and collects the ids in row order.
func readIDs(ctx context.Context, tx *sql.Tx, query string, args ...any) ([]int64, error) {
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}

	defer rows.Close()

	var ids []int64

	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}

		ids = append(ids, id)
	}

	return ids, rows.Err()
}

// refColumns maps a save-time RefDraft to the (inbound_id, ref/target group id) column
// values: inbound → the real inbound id; group → the persisted id at the referenced
// index; built-ins → both nil.
func refColumns(ref mihomo.RefDraft, groupID []int64) (inbound, group any, err error) {
	switch ref.Kind {
	case mihomo.PolicyInbound:
		if ref.InboundID == nil {
			return nil, nil, fmt.Errorf("inbound ref without inbound id")
		}

		return *ref.InboundID, nil, nil
	case mihomo.PolicyGroup:
		if ref.GroupIdx == nil || *ref.GroupIdx < 0 || *ref.GroupIdx >= len(groupID) {
			return nil, nil, fmt.Errorf("group ref index out of range: %v", ref.GroupIdx)
		}

		return nil, groupID[*ref.GroupIdx], nil
	default:
		return nil, nil, nil
	}
}

// providerColumn maps a RULE-SET rule's ProviderIdx to the provider_id column value
// (the persisted id at the referenced index); a nil index → nil column (non-RULE-SET).
func providerColumn(idx *int, providerID []int64) (any, error) {
	if idx == nil {
		return nil, nil
	}

	if *idx < 0 || *idx >= len(providerID) {
		return nil, fmt.Errorf("provider ref index out of range: %d", *idx)
	}

	return providerID[*idx], nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}

	return 0
}

// boolIntPtr maps an optional bool to a nullable integer column: nil → NULL, else 0/1.
func boolIntPtr(b *bool) any {
	if b == nil {
		return nil
	}

	return boolInt(*b)
}
