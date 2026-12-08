package mihomo

import (
	"encoding/json"
	"strings"
)

// JSON request DTOs for the mihomo-config save (anti-corruption boundary: the draft
// types stay free of json tags). A "group" ref carries the referenced group's ARRAY
// INDEX (groupIdx); a RULE-SET rule carries the provider's array index (providerIdx) —
// the persisted ids are assigned by SaveMihomoConfig, so the caller can't know them yet.
type policyRefDTO struct {
	Kind      string `json:"kind"`
	InboundID *int64 `json:"inboundId"`
	GroupIdx  *int   `json:"groupIdx"`
}

// ruleDTO is recursive (a logical rule's sub-rules in children); target is a pointer
// because it is optional — a sub-rule has none.
type ruleDTO struct {
	Type        string        `json:"type"`
	Value       *string       `json:"value"`
	ProviderIdx *int          `json:"providerIdx"`
	NoResolve   *bool         `json:"noResolve"`
	Target      *policyRefDTO `json:"target"`
	Children    []ruleDTO     `json:"children"`
}

type groupDTO struct {
	Name      string `json:"name"`
	Type      string `json:"type"`
	URL       string `json:"url"`
	Interval  *int   `json:"interval"`
	Tolerance *int   `json:"tolerance"`
	Lazy      *bool  `json:"lazy"`
	Hidden    bool   `json:"hidden"`
	Members   []struct {
		policyRefDTO
		Alias   string `json:"alias"`
		Default bool   `json:"default"`
	} `json:"members"`
}

type providerDTO struct {
	Name           string    `json:"name"`
	Source         string    `json:"source"`
	Behavior       string    `json:"behavior"`
	Format         string    `json:"format"`
	URL            string    `json:"url"`
	Interval       int       `json:"interval"`
	Mirror         bool      `json:"mirror"`
	MirrorInterval int       `json:"mirrorInterval"`
	ProxyIDs       []int64   `json:"proxyIds"`
	Matchers       []ruleDTO `json:"matchers"`
}

type configDTO struct {
	HideGlobal          bool `json:"hideGlobal"`
	BlockUnsupportedUDP bool `json:"blockUnsupportedUDP"`
	InboundAliases      []struct {
		InboundID int64  `json:"inboundId"`
		Name      string `json:"name"`
	} `json:"inboundAliases"`
	BaseYAML              string        `json:"baseYAML"`
	Groups                []groupDTO    `json:"groups"`
	Rules                 []ruleDTO     `json:"rules"`
	Providers             []providerDTO `json:"providers"`
	ProfileTitle          string        `json:"profileTitle"`
	Filename              string        `json:"filename"`
	ProfileUpdateInterval int           `json:"profileUpdateInterval"`
	ProxiesInterval       int           `json:"proxiesInterval"`
}

// DecodeConfig unmarshals the raw mihomo-config JSON (the admin form payload) into a
// ConfigDraft: routing rules, proxy-groups, rule-providers, base YAML and profile
// knobs, with group/provider references carried as array indices (the save-time
// convention). It only decodes/maps — the handler reads the body and reports errors.
// The profile fields are returned verbatim (trimmed); defaults are substituted by the
// consumer, not here.
func DecodeConfig(raw json.RawMessage) (ConfigDraft, error) {
	var dto configDTO
	if err := json.Unmarshal(raw, &dto); err != nil {
		return ConfigDraft{}, err
	}

	groups := make([]GroupDraft, 0, len(dto.Groups))
	for _, g := range dto.Groups {
		members := make([]RefDraft, 0, len(g.Members))
		for _, m := range g.Members {
			member := refFromDTO(m.policyRefDTO)
			member.Alias = strings.TrimSpace(m.Alias)
			member.Default = m.Default
			members = append(members, member)
		}

		groups = append(groups, GroupDraft{
			Name:      strings.TrimSpace(g.Name),
			Type:      ProxyGroupType(strings.TrimSpace(g.Type)),
			URL:       strings.TrimSpace(g.URL),
			Interval:  g.Interval,
			Tolerance: g.Tolerance,
			Lazy:      g.Lazy,
			Hidden:    g.Hidden,
			Members:   members,
		})
	}

	// Top-level rules are a non-nil empty slice (like groups/providers); rulesFromDTO
	// returns nil for an empty/leaf children list (so a leaf has Children nil).
	rules := rulesFromDTO(dto.Rules)
	if rules == nil {
		rules = []RuleDraft{}
	}

	// Keep every provider (empty name included) so ValidateRuleProviders can reject a
	// nameless one — silently dropping it would let a half-filled row "save" as a no-op.
	provs := make([]RuleProvider, 0, len(dto.Providers))
	for _, p := range dto.Providers {
		src := RuleProviderSource(strings.TrimSpace(p.Source))
		if src == "" {
			src = RuleProviderExternal
		}

		rp := RuleProvider{
			Name:           strings.TrimSpace(p.Name),
			Source:         src,
			Behavior:       p.Behavior,
			Format:         p.Format,
			URL:            strings.TrimSpace(p.URL),
			Interval:       p.Interval,
			Mirror:         p.Mirror,
			MirrorInterval: p.MirrorInterval,
			ProxyIDs:       p.ProxyIDs,
		}

		if src == RuleProviderAuthored {
			rp.Behavior = "classical"
			rp.Format = "text"
			rp.Mirror = false
			rp.MirrorInterval = 0
			rp.ProxyIDs = nil
			rp.Matchers = matchersFromDTO(p.Matchers)
		}

		provs = append(provs, rp)
	}

	var aliases map[int64]string
	if dto.InboundAliases != nil {
		aliases = make(map[int64]string, len(dto.InboundAliases))
		for _, a := range dto.InboundAliases {
			name := strings.TrimSpace(a.Name)
			if name == "" || strings.ContainsAny(name, ",") || strings.IndexFunc(name, isControl) >= 0 {
				return ConfigDraft{}, ErrInboundAliasInvalid
			}

			if _, exists := aliases[a.InboundID]; exists {
				return ConfigDraft{}, ErrInboundAliasRef
			}

			aliases[a.InboundID] = name
		}
	}

	return ConfigDraft{
		InboundAliases: aliases,
		Groups:         groups,
		Rules:          rules,
		Providers:      provs,
		BaseYAML:       dto.BaseYAML,
		Profile: Profile{
			HideGlobal:          dto.HideGlobal,
			BlockUnsupportedUDP: dto.BlockUnsupportedUDP,
			Title:               strings.TrimSpace(dto.ProfileTitle),
			Filename:            strings.TrimSpace(dto.Filename),
			UpdateInterval:      dto.ProfileUpdateInterval,
			ProxiesInterval:     dto.ProxiesInterval,
		},
	}, nil
}

// trimPtr trims a wire string pointer; an absent or whitespace-only value becomes nil
// (a value-taking rule with no value then trips ErrRuleValueRequired in validation).
func trimPtr(s *string) *string {
	if s == nil {
		return nil
	}

	v := strings.TrimSpace(*s)
	if v == "" {
		return nil
	}

	return &v
}

// rulesFromDTO maps JSON rules to RuleDrafts, recursively (a logical rule's sub-rules in
// children carry their own children). target is optional — a sub-rule has none, so it maps
// to a nil *RefDraft. Empty input maps to nil so a leaf rule round-trips with no children.
func rulesFromDTO(in []ruleDTO) []RuleDraft {
	if len(in) == 0 {
		return nil
	}

	out := make([]RuleDraft, 0, len(in))
	for _, ru := range in {
		var target *RefDraft

		if ru.Target != nil {
			t := refFromDTO(*ru.Target)
			target = &t
		}

		out = append(out, RuleDraft{
			Type:        RuleType(strings.TrimSpace(ru.Type)),
			Value:       trimPtr(ru.Value),
			ProviderIdx: ru.ProviderIdx,
			NoResolve:   ru.NoResolve,
			Target:      target,
			Children:    rulesFromDTO(ru.Children),
		})
	}

	return out
}

// matchersFromDTO maps JSON authored matchers to RoutingRule trees, recursively. Any
// disallowed target or providerIdx in the wire payload is preserved so validation can
// reject it explicitly instead of silently dropping it.
func matchersFromDTO(in []ruleDTO) []RoutingRule {
	if len(in) == 0 {
		return nil
	}

	out := make([]RoutingRule, 0, len(in))
	for _, ru := range in {
		var target *PolicyRef
		if ru.Target != nil {
			target = &PolicyRef{Kind: PolicyKind(strings.TrimSpace(ru.Target.Kind))}
		}

		var providerID *int64

		if ru.ProviderIdx != nil {
			id := int64(*ru.ProviderIdx)
			providerID = &id
		}

		out = append(out, RoutingRule{
			Type:       RuleType(strings.TrimSpace(ru.Type)),
			Value:      trimPtr(ru.Value),
			ProviderID: providerID,
			NoResolve:  ru.NoResolve,
			Target:     target,
			Children:   matchersFromDTO(ru.Children),
		})
	}

	return out
}

// refFromDTO maps a JSON policy ref to a RefDraft. A group ref carries the array index
// (the save convention); an inbound ref carries the real inbound id.
func refFromDTO(d policyRefDTO) RefDraft {
	ref := RefDraft{Kind: PolicyKind(strings.TrimSpace(d.Kind))}

	switch ref.Kind {
	case PolicyInbound:
		ref.InboundID = d.InboundID
	case PolicyGroup:
		ref.GroupIdx = d.GroupIdx
	}

	return ref
}
