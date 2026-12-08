package routing

import (
	"context"
	"database/sql"
	"fmt"
)

// CloneConfig copies all mihomo content (proxy-groups + members, routing rules,
// rule-providers, settings, profile) from srcConfigID into dstConfigID, within the
// caller's transaction. It is the engine-specific half of configs.CreateUserConfig (the
// generic anchor repo owns the tx and calls this through a narrow cloner contract),
// so a custom config starts as a full snapshot of the base.
//
// Group AND provider ids change on copy, so member ref_group_id / rule target_group_id
// are remapped to the cloned groups and a RULE-SET rule's provider_id to the cloned
// providers. Rows are fully read before any insert: SQLite runs on a single connection,
// so an open query can't overlap writes on the same tx. Inserts are batched (one
// multi-row INSERT per table, like SaveMihomoConfig); the new ids of the id'd tables
// (groups, providers) are read back in the same order they were inserted to build the
// old→new remap (dst is a fresh config, so its rows are exactly the clones).
func (r *Repository) CloneConfig(ctx context.Context, tx *sql.Tx, srcConfigID, dstConfigID int64) error {
	groupMap, err := cloneGroups(ctx, tx, srcConfigID, dstConfigID)
	if err != nil {
		return err
	}

	if err := cloneMembers(ctx, tx, srcConfigID, groupMap); err != nil {
		return err
	}

	provMap, err := cloneProviders(ctx, tx, srcConfigID, dstConfigID)
	if err != nil {
		return err
	}

	if err := cloneAuthoredMatchers(ctx, tx, srcConfigID, provMap); err != nil {
		return err
	}

	if err := cloneRules(ctx, tx, srcConfigID, dstConfigID, groupMap, provMap); err != nil {
		return err
	}

	if err := cloneSettings(ctx, tx, srcConfigID, dstConfigID); err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, `INSERT INTO mihomo_inbound_aliases(config_id,inbound_id,name)
 SELECT ?,inbound_id,name FROM mihomo_inbound_aliases WHERE config_id=?`, dstConfigID, srcConfigID); err != nil {
		return fmt.Errorf("tx.ExecContext: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `INSERT INTO outbound_proxy_rule_providers(proxy_id,config_id,provider_name)
 SELECT proxy_id,?,provider_name FROM outbound_proxy_rule_providers WHERE config_id=?`, dstConfigID, srcConfigID); err != nil {
		return fmt.Errorf("clone outbound_proxy_rule_providers: %w", err)
	}

	return cloneProfile(ctx, tx, srcConfigID, dstConfigID)
}

// cloneGroups copies the groups (one batched INSERT) and returns the old→new group id
// remap. Source order is by position; the new ids are read back by position too, so the
// i-th old group pairs with the i-th new id.
func cloneGroups(ctx context.Context, tx *sql.Tx, src, dst int64) (map[int64]int64, error) {
	type group struct {
		id        int64
		position  int
		name      string
		typ       string
		url       string
		interval  sql.Null[int64]
		tolerance sql.Null[int64]
		lazy      sql.Null[int64]
		hidden    int
	}

	rows, err := tx.QueryContext(ctx,
		`SELECT id,position,name,type,url,interval,tolerance,lazy,hidden
		   FROM mihomo_proxy_groups WHERE config_id=? ORDER BY position`, src)
	if err != nil {
		return nil, err
	}

	var groups []group

	for rows.Next() {
		var g group
		if err := rows.Scan(&g.id, &g.position, &g.name, &g.typ, &g.url, &g.interval, &g.tolerance, &g.lazy, &g.hidden); err != nil {
			rows.Close()
			return nil, err
		}

		groups = append(groups, g)
	}

	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}

	rows.Close()

	groupRows := make([][]any, len(groups))
	for i, g := range groups {
		groupRows[i] = []any{dst, g.position, g.name, g.typ, g.url, g.interval, g.tolerance, g.lazy, g.hidden}
	}

	if err := batchInsert(ctx, tx, "mihomo_proxy_groups",
		[]string{"config_id", "position", "name", "type", "url", "interval", "tolerance", "lazy", "hidden"}, groupRows); err != nil {
		return nil, err
	}

	newIDs, err := readIDs(ctx, tx, `SELECT id FROM mihomo_proxy_groups WHERE config_id=? ORDER BY position`, dst)
	if err != nil {
		return nil, err
	}

	idMap := make(map[int64]int64, len(groups))
	for i, g := range groups {
		idMap[g.id] = newIDs[i]
	}

	return idMap, nil
}

// cloneMembers copies members (one batched INSERT), remapping group_id and ref_group_id
// to the clones.
func cloneMembers(ctx context.Context, tx *sql.Tx, src int64, idMap map[int64]int64) error {
	if len(idMap) == 0 {
		return nil
	}

	type member struct {
		groupID   int64
		position  int
		kind      string
		inboundID sql.Null[int64]
		refGroup  sql.Null[int64]
		alias     string
		isDefault int
	}

	rows, err := tx.QueryContext(ctx,
		`SELECT group_id,position,kind,inbound_id,ref_group_id,alias,is_default
		   FROM mihomo_proxy_group_members
		  WHERE group_id IN (SELECT id FROM mihomo_proxy_groups WHERE config_id=?)
		  ORDER BY group_id,position`, src)
	if err != nil {
		return err
	}

	var members []member

	for rows.Next() {
		var m member
		if err := rows.Scan(&m.groupID, &m.position, &m.kind, &m.inboundID, &m.refGroup, &m.alias, &m.isDefault); err != nil {
			rows.Close()
			return err
		}

		members = append(members, m)
	}

	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}

	rows.Close()

	var memberRows [][]any

	for _, m := range members {
		newGroup, ok := idMap[m.groupID]
		if !ok {
			continue
		}

		var refGroup any
		if m.refGroup.Valid {
			if mapped, ok := idMap[m.refGroup.V]; ok {
				refGroup = mapped
			}
		}

		var inbound any
		if m.inboundID.Valid {
			inbound = m.inboundID.V
		}

		memberRows = append(memberRows, []any{newGroup, m.position, m.kind, inbound, refGroup, m.alias, m.isDefault})
	}

	return batchInsert(ctx, tx, "mihomo_proxy_group_members",
		[]string{"group_id", "position", "kind", "inbound_id", "ref_group_id", "alias", "is_default"}, memberRows)
}

// cloneRules copies the config's routing rules — recursive: top-level rules and their
// sub-rules live in one table via parent_id — in ONE batched INSERT, remapping config_id
// to dst, parent_id to the cloned rules, target_group_id to the cloned groups, and a
// RULE-SET's provider_id to the cloned providers. Source rows are read ordered by id: a
// parent always precedes its children (a parent's id is smaller — see insertRules), so the
// pre-assigned new ids (from MAX(id), like insertRules) are mapped parent-before-child and
// every parent_id remap resolves.
func cloneRules(ctx context.Context, tx *sql.Tx, src, dst int64, groupMap, provMap map[int64]int64) error {
	type rule struct {
		id         int64
		parentID   sql.Null[int64]
		position   int
		typ        string
		value      sql.Null[string]
		providerID sql.Null[int64]
		noResolve  int
		kind       sql.Null[string]
		inboundID  sql.Null[int64]
		groupID    sql.Null[int64]
	}

	rows, err := tx.QueryContext(ctx,
		`SELECT id,parent_id,position,type,value,provider_id,no_resolve,target_kind,inbound_id,target_group_id
		   FROM mihomo_routing_rules WHERE config_id=? ORDER BY id`, src)
	if err != nil {
		return err
	}

	var rules []rule

	for rows.Next() {
		var ru rule
		if err := rows.Scan(&ru.id, &ru.parentID, &ru.position, &ru.typ, &ru.value, &ru.providerID, &ru.noResolve, &ru.kind, &ru.inboundID, &ru.groupID); err != nil {
			rows.Close()
			return err
		}

		rules = append(rules, ru)
	}

	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}

	rows.Close()

	base, err := maxRuleID(ctx, tx)
	if err != nil {
		return err
	}

	idMap := make(map[int64]int64, len(rules)) // old rule id -> new (pre-assigned) rule id

	ruleRows := make([][]any, len(rules))

	for i, ru := range rules {
		newID := base + int64(i) + 1
		idMap[ru.id] = newID

		var parent, kind, inbound, group, provider any

		if ru.parentID.Valid {
			parent = idMap[ru.parentID.V] // parent has a smaller id → already mapped
		}

		if ru.kind.Valid {
			kind = ru.kind.V
		}

		if ru.inboundID.Valid {
			inbound = ru.inboundID.V
		}

		if ru.groupID.Valid {
			if mapped, ok := groupMap[ru.groupID.V]; ok {
				group = mapped
			}
		}

		if ru.providerID.Valid {
			if mapped, ok := provMap[ru.providerID.V]; ok {
				provider = mapped
			}
		}

		ruleRows[i] = []any{newID, dst, parent, ru.position, ru.typ, ru.value, provider, ru.noResolve, kind, inbound, group}
	}

	return batchInsert(ctx, tx, "mihomo_routing_rules",
		[]string{"id", "config_id", "parent_id", "position", "type", "value", "provider_id", "no_resolve", "target_kind", "inbound_id", "target_group_id"},
		ruleRows)
}

// cloneProviders copies the rule-providers (one batched INSERT) under the new config_id
// and returns the old→new provider id remap (a RULE-SET rule's provider_id is remapped
// through it). Source order is by id; the new ids are read back by id too, so the i-th
// old provider pairs with the i-th new id.
func cloneProviders(ctx context.Context, tx *sql.Tx, src, dst int64) (map[int64]int64, error) {
	type prov struct {
		id             int64
		name           string
		source         string
		behavior       string
		format         string
		mirror         int
		url            string
		interval       int
		mirrorInterval int
	}

	rows, err := tx.QueryContext(ctx,
		`SELECT id,name,source,behavior,format,mirror,url,interval,mirror_interval
		   FROM mihomo_rule_providers WHERE config_id=? ORDER BY id`, src)
	if err != nil {
		return nil, err
	}

	var provs []prov

	for rows.Next() {
		var p prov
		if err := rows.Scan(&p.id, &p.name, &p.source, &p.behavior, &p.format, &p.mirror, &p.url, &p.interval, &p.mirrorInterval); err != nil {
			rows.Close()
			return nil, err
		}

		provs = append(provs, p)
	}

	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}

	rows.Close()

	provRows := make([][]any, len(provs))
	for i, p := range provs {
		provRows[i] = []any{dst, p.name, p.source, p.behavior, p.format, p.mirror, p.url, p.interval, p.mirrorInterval}
	}

	if err := batchInsert(ctx, tx, "mihomo_rule_providers",
		[]string{"config_id", "name", "source", "behavior", "format", "mirror", "url", "interval", "mirror_interval"}, provRows); err != nil {
		return nil, err
	}

	newIDs, err := readIDs(ctx, tx, `SELECT id FROM mihomo_rule_providers WHERE config_id=? ORDER BY id`, dst)
	if err != nil {
		return nil, err
	}

	idMap := make(map[int64]int64, len(provs))
	for i, p := range provs {
		idMap[p.id] = newIDs[i]
	}

	return idMap, nil
}

// cloneAuthoredMatchers copies the authored providers' matcher trees (recursive via
// parent_id, in ONE batched INSERT), remapping provider_id to the cloned providers and
// parent_id to the cloned matchers.
func cloneAuthoredMatchers(ctx context.Context, tx *sql.Tx, src int64, provMap map[int64]int64) error {
	if len(provMap) == 0 {
		return nil
	}

	type matcher struct {
		id        int64
		provider  int64
		parentID  sql.Null[int64]
		position  int
		typ       string
		value     sql.Null[string]
		noResolve int
	}

	rows, err := tx.QueryContext(ctx,
		`SELECT id,provider_id,parent_id,position,type,value,no_resolve
		   FROM mihomo_authored_matchers
		  WHERE provider_id IN (SELECT id FROM mihomo_rule_providers WHERE config_id=?)
		  ORDER BY id`, src)
	if err != nil {
		return err
	}

	var matchers []matcher

	for rows.Next() {
		var m matcher
		if err := rows.Scan(&m.id, &m.provider, &m.parentID, &m.position, &m.typ, &m.value, &m.noResolve); err != nil {
			rows.Close()
			return err
		}

		matchers = append(matchers, m)
	}

	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}

	rows.Close()

	if len(matchers) == 0 {
		return nil
	}

	base, err := maxAuthoredMatcherID(ctx, tx)
	if err != nil {
		return err
	}

	idMap := make(map[int64]int64, len(matchers))

	var (
		matcherRows [][]any
		n           int64
	)

	for _, m := range matchers {
		newProv, ok := provMap[m.provider]
		if !ok {
			continue
		}

		n++
		newID := base + n
		idMap[m.id] = newID

		var parent any
		if m.parentID.Valid {
			parent = idMap[m.parentID.V]
		}

		matcherRows = append(matcherRows, []any{newID, newProv, parent, m.position, m.typ, m.value, m.noResolve})
	}

	return batchInsert(ctx, tx, "mihomo_authored_matchers",
		[]string{"id", "provider_id", "parent_id", "position", "type", "value", "no_resolve"}, matcherRows)
}

// cloneSettings copies the free-form settings (base_yaml) under the new config_id.
func cloneSettings(ctx context.Context, tx *sql.Tx, src, dst int64) error {
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO mihomo_settings(config_id,key,value)
		 SELECT ?,key,value FROM mihomo_settings WHERE config_id=?`, dst, src); err != nil {
		return err
	}

	return nil
}

// cloneProfile copies the subscription-profile row (title, filename, update interval)
// under the new config_id. A missing source row copies nothing — the clone then falls
// back to defaults like any config without a profile row.
func cloneProfile(ctx context.Context, tx *sql.Tx, src, dst int64) error {
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO mihomo_profile(config_id,title,filename,hide_global,block_unsupported_udp,update_interval,proxies_interval)
		 SELECT ?,title,filename,hide_global,block_unsupported_udp,update_interval,proxies_interval FROM mihomo_profile WHERE config_id=?`, dst, src); err != nil {
		return err
	}

	return nil
}
