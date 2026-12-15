package mihomo

import (
	"fmt"
	"strconv"
	"strings"
)

// infoChecks is the ordered registry of checks that report every place where the
// Mihomo YAML renderer synthesizes hidden entities (groups, wrappers, guards, sub-rules).
var infoChecks = []Check{
	{Name: "profile_hide_global", Run: checkProfileHideGlobalInfo},
	{Name: "group_static_aliases", Run: checkGroupStaticAliasesInfo},
	{Name: "rule_direct_inbound", Run: checkRuleDirectInboundInfo},
	{Name: "rule_udp_guard", Run: checkRuleUDPGuardInfo},
}

// AnalyzeInfos reports all non-blocking info indicators describing hidden YAML entities
// that subgen synthesizes when rendering d (scoped to available inbounds when provided).
func AnalyzeInfos(d ConfigDraft, inbounds map[int64]InboundInfo) []Diagnostic {
	return runRegistry(infoChecks, d, inbounds)
}

func checkProfileHideGlobalInfo(d ConfigDraft, _ map[int64]InboundInfo) []Diagnostic {
	if !d.Profile.HideGlobal {
		return nil
	}

	for _, g := range d.Groups {
		if g.Name == "GLOBAL" {
			return nil
		}
	}

	return []Diagnostic{newDiagnostic(SectionProfile, CodeInfoHiddenGlobal, nil)}
}

type indexedRef struct {
	idx int
	ref RefDraft
}

func checkGroupStaticAliasesInfo(d ConfigDraft, _ map[int64]InboundInfo) []Diagnostic {
	var out []Diagnostic

	for i, g := range d.Groups {
		indexed := make([]indexedRef, len(g.Members))
		for mi, m := range g.Members {
			indexed[mi] = indexedRef{idx: mi, ref: m}
		}

		// Mirror ProxyGroup.SplitMembers: only members staying in static `proxies:`
		// receive a hidden single-member alias wrapper; trailing DIRECT/REJECT in
		// provider-backed groups are aliased live inside `use: [group-<name>]`.
		staticRefs, _ := splitGroupMembers(g.Type, indexed, func(item indexedRef) PolicyKind { return item.ref.Kind })

		var (
			memberIndices []int
			aliases       []string
		)

		for _, item := range staticRefs {
			if item.ref.Kind == PolicyInbound || item.ref.Alias == "" {
				continue
			}

			memberIndices = append(memberIndices, item.idx)
			aliases = append(aliases, item.ref.Alias)
		}

		if len(memberIndices) == 0 {
			continue
		}

		idx := i
		gName := groupDisplayName(g.Name, i)
		diag := newDiagnostic(SectionGroups, CodeInfoStaticAliasWrappers, map[string]string{
			"group":   gName,
			"aliases": strings.Join(aliases, ", "),
		})
		diag.GroupIdx = &idx
		diag.MemberIndices = memberIndices
		diag.TargetName = gName
		out = append(out, diag)
	}

	return out
}

func checkRuleDirectInboundInfo(d ConfigDraft, inbounds map[int64]InboundInfo) []Diagnostic {
	var out []Diagnostic

	for i, r := range d.Rules {
		if r.Target == nil || r.Target.Kind != PolicyInbound || r.Target.InboundID == nil {
			continue
		}

		id := *r.Target.InboundID

		name, ok := resolveInboundLabel(id, "", false, d.InboundAliases, inbounds)
		if !ok {
			continue
		}

		idx := i
		diag := newDiagnostic(SectionRules, CodeInfoDirectInboundWrapper, map[string]string{
			"inbound":   name,
			"inboundId": strconv.FormatInt(id, 10),
		})
		diag.RuleIdx = &idx
		diag.RuleType = string(r.Type)
		diag.TargetName = name
		diag.Inbounds = []string{name}
		out = append(out, diag)
	}

	return out
}

func checkRuleUDPGuardInfo(d ConfigDraft, inbounds map[int64]InboundInfo) []Diagnostic {
	if !d.Profile.BlockUnsupportedUDP {
		return nil
	}

	var out []Diagnostic

	for i, r := range d.Rules {
		if r.Target == nil {
			continue
		}

		if r.Target.Kind != PolicyInbound && r.Target.Kind != PolicyGroup {
			continue
		}

		if r.Target.Kind == PolicyInbound && r.Target.InboundID != nil {
			if _, ok := resolveInboundLabel(*r.Target.InboundID, "", false, d.InboundAliases, inbounds); !ok {
				continue
			}
		}

		if refCanPass(*r.Target, d.Groups, map[int]bool{}) {
			continue
		}

		code := CodeInfoUDPGuardAND

		switch {
		case r.Type.IsMatch():
			code = CodeInfoUDPGuardMatch
		case ruleHasNoResolve(r):
			code = CodeInfoUDPGuardSubRule
		}

		idx := i
		diag := newDiagnostic(SectionRules, code, map[string]string{
			"ruleType": string(r.Type),
		})
		diag.RuleIdx = &idx
		diag.RuleType = string(r.Type)
		diag.TargetName = refLabel(*r.Target, d.Groups)
		out = append(out, diag)
	}

	return out
}

func ruleHasNoResolve(r RuleDraft) bool {
	if r.NoResolve != nil && *r.NoResolve {
		return true
	}

	for _, c := range r.Children {
		if ruleHasNoResolve(c) {
			return true
		}
	}

	return false
}

func resolveInboundLabel(id int64, memberAlias string, preferMemberAlias bool, aliases map[int64]string, inbounds map[int64]InboundInfo) (string, bool) {
	var name string

	if len(inbounds) > 0 {
		if info, ok := inbounds[id]; ok {
			if !info.Available {
				return "", false
			}

			name = strings.TrimSpace(info.Name)
		}
	}

	if name == "" && aliases != nil {
		name = strings.TrimSpace(aliases[id])
	}

	if preferMemberAlias && strings.TrimSpace(memberAlias) != "" {
		name = strings.TrimSpace(memberAlias)
	}

	if name == "" {
		name = fmt.Sprintf("#%d", id)
	}

	return name, true
}
