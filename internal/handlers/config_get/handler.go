// Package config_get implements the configGet operation (GET /admin/api/config/mihomo)
// — the mihomo routing config (proxy-groups, rules, rule-providers, base YAML). Without
// ?user it returns the base config; with ?user=<id> that user's custom config (404 if
// none).
package config_get

import (
	"context"
	"log/slog"
	"maps"
	"slices"

	"github.com/postlog/subgen/internal/mihomo"
	"github.com/postlog/subgen/internal/oas"
)

// Handler serves a mihomo config (base or a user's custom).
type Handler struct {
	users   usersRepo
	routing routingRepo
}

// New builds the handler.
func New(routing routingRepo, users usersRepo) *Handler {
	return &Handler{routing: routing, users: users}
}

// ConfigGet implements oas.Handler.
func (h *Handler) ConfigGet(ctx context.Context, params oas.ConfigGetParams) (oas.ConfigGetRes, error) {
	var owner *int64
	if params.User.IsSet() {
		owner = &params.User.Value
	}

	stored, version, err := h.routing.EditorProfile(ctx, owner)
	if err != nil {
		slog.Error("handler config_get: read editor profile failed", "user", params.User.Or(0), "err", err)
		return nil, err
	}

	if version.ID == 0 {
		if owner != nil {
			return &oas.ConfigGetNotFound{}, nil
		}

		return &oas.MihomoConfig{Revision: oas.NewOptInt64(0), Groups: []oas.MihomoGroup{}, Rules: []oas.MihomoRule{}, Providers: []oas.MihomoProvider{}}, nil
	}

	profile := stored.Profile
	groups, rps := stored.Groups, stored.Providers

	idx := map[int64]int{} // group id -> array index
	for i, g := range groups {
		idx[g.ID] = i
	}

	provIdx := map[int64]int{} // rule_provider id -> array index
	for i, rp := range rps {
		provIdx[rp.ID] = i
	}

	out := &oas.MihomoConfig{
		Revision:              oas.NewOptInt64(version.Revision),
		BaseYAML:              stored.BaseYAML,
		HideGlobal:            oas.NewOptBool(profile.HideGlobal),
		BlockUnsupportedUDP:   oas.NewOptBool(profile.BlockUnsupportedUDP),
		ProfileTitle:          profile.Title,
		Filename:              profile.Filename,
		ProfileUpdateInterval: profile.UpdateInterval,
		ProxiesInterval:       profile.ProxiesInterval,
	}

	aliases := stored.InboundAliases
	for _, id := range slices.Sorted(maps.Keys(aliases)) {
		out.InboundAliases = append(out.InboundAliases, oas.InboundAlias{InboundId: id, Name: aliases[id]})
	}

	if params.User.IsSet() {
		user, err := h.users.Get(ctx, params.User.Value)
		if err != nil {
			slog.Error("handler config_get: read user assignments failed", "userID", params.User.Value, "err", err)
			return nil, err
		}

		for _, conn := range user.Connections {
			out.AssignedInboundIds = append(out.AssignedInboundIds, conn.InboundID)
		}
	}

	out.Groups = make([]oas.MihomoGroup, 0, len(groups))
	for _, g := range groups {
		members := make([]oas.MihomoGroupMember, 0, len(g.Members))
		for _, m := range g.Members {
			ref := refToView(m, idx)

			member := oas.MihomoGroupMember{Kind: ref.Kind, InboundId: ref.InboundId, GroupIdx: ref.GroupIdx}
			if m.Alias != "" {
				member.Alias = oas.NewOptString(m.Alias)
			}

			if m.Default {
				member.Default = oas.NewOptBool(true)
			}

			members = append(members, member)
		}

		mg := oas.MihomoGroup{Name: g.Name, Type: g.Type.String(), URL: g.URL, Members: members}

		if g.Interval != nil {
			mg.Interval = oas.NewOptInt(*g.Interval)
		}

		if g.Tolerance != nil {
			mg.Tolerance = oas.NewOptInt(*g.Tolerance)
		}

		if g.Lazy != nil {
			mg.Lazy = oas.NewOptBool(*g.Lazy)
		}

		if g.Hidden {
			mg.Hidden = oas.NewOptBool(true)
		}

		out.Groups = append(out.Groups, mg)
	}

	out.Rules = make([]oas.MihomoRule, 0, len(stored.Rules))
	for _, r := range stored.Rules {
		out.Rules = append(out.Rules, ruleToView(r, idx, provIdx))
	}

	out.Providers = make([]oas.MihomoProvider, 0, len(rps))
	for _, rp := range rps {
		mp := oas.MihomoProvider{
			Name: rp.Name, Source: oas.NewOptString(string(rp.Source)), Behavior: rp.Behavior, Format: rp.Format,
			URL: rp.URL, Interval: rp.Interval, Mirror: rp.Mirror, MirrorInterval: rp.MirrorInterval,
		}

		if len(rp.ProxyIDs) > 0 {
			mp.ProxyIds = make([]int64, len(rp.ProxyIDs))
			copy(mp.ProxyIds, rp.ProxyIDs)
		}

		for _, m := range rp.Matchers {
			mp.Matchers = append(mp.Matchers, ruleToView(m, idx, provIdx))
		}

		out.Providers = append(out.Providers, mp)
	}

	return out, nil
}

// ruleToView converts a stored RoutingRule to the wire shape, recursively (a logical
// rule's sub-rules in children). A top-level rule carries its target; a sub-rule (Target
// nil) has none. A RULE-SET's provider id becomes its array index (real ids never leave);
// idx maps a group id to its array index for the target.
func ruleToView(r mihomo.RoutingRule, idx, provIdx map[int64]int) oas.MihomoRule {
	mr := oas.MihomoRule{Type: r.Type.String()}

	if r.Target != nil {
		mr.Target = oas.NewOptPolicyRef(refToView(*r.Target, idx))
	}

	if r.Value != nil {
		mr.Value = oas.NewOptString(*r.Value)
	}

	if r.NoResolve != nil {
		mr.NoResolve = oas.NewOptBool(*r.NoResolve)
	}

	if r.ProviderID != nil {
		if i, ok := provIdx[*r.ProviderID]; ok {
			mr.ProviderIdx = oas.NewOptInt(i)
		}
	}

	for _, c := range r.Children {
		mr.Children = append(mr.Children, ruleToView(c, idx, provIdx))
	}

	return mr
}

// refToView converts a stored PolicyRef to the wire shape: an inbound ref carries the
// inbound id; a group ref's id becomes its array index.
func refToView(ref mihomo.PolicyRef, idx map[int64]int) oas.PolicyRef {
	v := oas.PolicyRef{Kind: string(ref.Kind)}

	if ref.Kind == mihomo.PolicyInbound && ref.InboundID != nil {
		v.InboundId = oas.NewOptInt64(*ref.InboundID)
	}

	if ref.Kind == mihomo.PolicyGroup && ref.GroupID != nil {
		if i, ok := idx[*ref.GroupID]; ok {
			v.GroupIdx = oas.NewOptInt(i)
		}
	}

	return v
}
