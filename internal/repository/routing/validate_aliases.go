package routing

import (
	"context"
	"fmt"

	"github.com/postlog/subgen/internal/mihomo"
)

// ValidateInboundAliases performs a read-only dry-run of all DB-backed inbound reference
// and alias uniqueness checks (used by validate_mihomo_config without mutating SQLite).
func (r *Repository) ValidateInboundAliases(ctx context.Context, draft mihomo.ConfigDraft) error {
	rows, err := r.db.QueryContext(ctx, `SELECT id, name FROM node_inbounds`)
	if err != nil {
		return fmt.Errorf("routing.ValidateInboundAliases: %w", err)
	}

	defer rows.Close()

	inbounds := make(map[int64]string)

	for rows.Next() {
		var (
			id   int64
			name string
		)

		if err := rows.Scan(&id, &name); err != nil {
			return fmt.Errorf("routing.ValidateInboundAliases scan: %w", err)
		}

		inbounds[id] = name
	}

	if err := rows.Err(); err != nil {
		return fmt.Errorf("routing.ValidateInboundAliases rows: %w", err)
	}

	// Verify all inbound_ids referenced by group members and rules exist.
	for _, g := range draft.Groups {
		for _, m := range g.Members {
			if m.Kind == mihomo.PolicyInbound && (m.InboundID == nil || inbounds[*m.InboundID] == "") {
				return mihomo.ErrInboundAliasRef
			}
		}
	}

	for _, rule := range draft.Rules {
		if rule.Target != nil && rule.Target.Kind == mihomo.PolicyInbound && (rule.Target.InboundID == nil || inbounds[*rule.Target.InboundID] == "") {
			return mihomo.ErrInboundAliasRef
		}
	}

	// Build effective proxy name per inbound after applying draft.InboundAliases.
	effective := make(map[int64]string, len(inbounds))
	for id, name := range inbounds {
		effective[id] = name
	}

	groupNames := make(map[string]bool, len(draft.Groups))
	for _, g := range draft.Groups {
		groupNames[g.Name] = true
	}

	seenAlias := make(map[string]bool, len(draft.InboundAliases))
	for id, alias := range draft.InboundAliases {
		if _, ok := inbounds[id]; !ok {
			return mihomo.ErrInboundAliasRef
		}

		if seenAlias[alias] {
			return mihomo.AliasConflict{Name: alias, Err: mihomo.ErrAliasProxyConflict}
		}

		seenAlias[alias] = true
		effective[id] = alias

		if groupNames[alias] {
			return mihomo.AliasConflict{Name: alias, Err: mihomo.ErrAliasGroupConflict}
		}

		if mihomo.IsReservedPolicyName(alias) {
			return mihomo.AliasConflict{Name: alias, Err: mihomo.ErrAliasReserved}
		}
	}

	// Check effective proxy names for duplicates across all inbounds and conflicts with groups.
	seenEffective := make(map[string]bool, len(effective))
	for _, name := range effective {
		if seenEffective[name] {
			return mihomo.AliasConflict{Name: name, Err: mihomo.ErrAliasProxyConflict}
		}

		if groupNames[name] {
			return mihomo.AliasConflict{Name: name, Err: mihomo.ErrAliasGroupConflict}
		}

		seenEffective[name] = true
	}

	// Check group member aliases against reserved names, groups, duplicates, and effective proxies.
	usedMember := make(map[string]bool, len(draft.Groups)+len(seenEffective))
	for _, g := range draft.Groups {
		usedMember[g.Name] = true
	}

	for name := range seenEffective {
		usedMember[name] = true
	}

	for _, g := range draft.Groups {
		for _, m := range g.Members {
			if m.Alias == "" {
				continue
			}

			if mihomo.IsReservedPolicyName(m.Alias) || usedMember[m.Alias] {
				return mihomo.AliasConflict{Name: m.Alias, Err: mihomo.ErrMemberAliasConflict}
			}

			usedMember[m.Alias] = true
		}
	}

	return nil
}
