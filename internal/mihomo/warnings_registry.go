package mihomo

import (
	"strconv"
	"strings"
)

// warningChecks is the ordered registry of non-blocking semantic checks executed by
// AnalyzeWarnings.
var warningChecks = []Check{
	{Name: "match_rules", Run: checkMatchWarnings},
	{Name: "udp_leak_pass", Run: checkUDPLeakPassWarnings},
}

// AnalyzeWarnings computes non-blocking semantic warnings for a ConfigDraft:
// MATCH rule placement/reachability and PASS + blockUnsupportedUDP + udp:false
// leak paths (scoped to available inbounds). Safe on cyclic or incomplete drafts.
func AnalyzeWarnings(d ConfigDraft, inbounds map[int64]InboundInfo) []Diagnostic {
	return runRegistry(warningChecks, d, inbounds)
}

func checkMatchWarnings(d ConfigDraft, _ map[int64]InboundInfo) []Diagnostic {
	var out []Diagnostic

	rules := d.Rules
	groups := d.Groups
	hasMatch := false

	for _, r := range rules {
		if r.Type.IsMatch() {
			hasMatch = true
			break
		}
	}

	if !hasMatch {
		return []Diagnostic{newDiagnostic(SectionRules, CodeNoMatchRule, nil)}
	}

	lastIdx := len(rules) - 1
	if !rules[lastIdx].Type.IsMatch() {
		idx := lastIdx
		diag := newDiagnostic(SectionRules, CodeLastRuleNotMatch, nil)
		diag.RuleIdx = &idx
		out = append(out, diag)
	}

	for i, r := range rules {
		if !r.Type.IsMatch() || i == lastIdx {
			continue
		}

		if r.Target == nil || refCanPass(*r.Target, groups, map[int]bool{}) {
			continue
		}

		idx := i
		diag := newDiagnostic(SectionRules, CodeUnreachableAfter, map[string]string{
			"ruleNum": strconv.Itoa(i + 1),
		})
		diag.RuleIdx = &idx
		diag.RuleType = string(r.Type)
		diag.TargetName = refLabel(*r.Target, groups)
		out = append(out, diag)
	}

	return out
}

func checkUDPLeakPassWarnings(d ConfigDraft, inbounds map[int64]InboundInfo) []Diagnostic {
	if !d.Profile.BlockUnsupportedUDP || len(inbounds) == 0 {
		return nil
	}

	var out []Diagnostic

	groups := d.Groups
	rules := d.Rules

	for i, g := range groups {
		gRef := RefDraft{Kind: PolicyGroup, GroupIdx: &i}
		if !refCanPass(gRef, groups, map[int]bool{}) {
			continue
		}

		names := refNoUDPInbounds(gRef, groups, inbounds, map[int]bool{})
		if len(names) == 0 {
			continue
		}

		var leakingMembers []int

		for mi, m := range g.Members {
			if len(refNoUDPInbounds(m, groups, inbounds, map[int]bool{})) > 0 {
				leakingMembers = append(leakingMembers, mi)
			}
		}

		idx := i
		gName := groupDisplayName(g.Name, i)

		diag := newDiagnostic(SectionGroups, CodeUDPLeakPassGroup, map[string]string{
			"group":    gName,
			"inbounds": strings.Join(names, ", "),
		})
		diag.GroupIdx = &idx
		diag.MemberIndices = leakingMembers
		diag.TargetName = gName
		diag.Inbounds = names
		out = append(out, diag)
	}

	lastIdx := len(rules) - 1
	for i, r := range rules {
		if r.Target == nil || !refCanPass(*r.Target, groups, map[int]bool{}) {
			continue
		}

		names := refNoUDPInbounds(*r.Target, groups, inbounds, map[int]bool{})
		if len(names) == 0 {
			continue
		}

		idx := i
		targetName := refLabel(*r.Target, groups)
		fallsToDirect := i == lastIdx

		dest := "later rules"
		if fallsToDirect {
			dest = "DIRECT"
		}

		diag := newDiagnostic(SectionRules, CodeUDPLeakPassRule, map[string]string{
			"ruleNum":  strconv.Itoa(i + 1),
			"ruleType": string(r.Type),
			"target":   targetName,
			"inbounds": strings.Join(names, ", "),
			"dest":     dest,
		})
		diag.RuleIdx = &idx
		diag.RuleType = string(r.Type)
		diag.TargetName = targetName
		diag.Inbounds = names
		diag.FallsToDirect = fallsToDirect
		out = append(out, diag)
	}

	return out
}

func refNoUDPInbounds(ref RefDraft, groups []GroupDraft, inbounds map[int64]InboundInfo, seen map[int]bool) []string {
	if ref.Kind == PolicyInbound {
		if ref.InboundID == nil {
			return nil
		}

		info, ok := inbounds[*ref.InboundID]
		if !ok || !info.Available || info.UDP {
			return nil
		}

		return []string{info.Name}
	}

	if ref.Kind != PolicyGroup || ref.GroupIdx == nil {
		return nil
	}

	idx := *ref.GroupIdx
	if idx < 0 || idx >= len(groups) || seen[idx] {
		return nil
	}

	seen[idx] = true

	var (
		out  []string
		uniq = map[string]bool{}
	)

	for _, m := range groups[idx].Members {
		branchSeen := make(map[int]bool, len(seen))
		for k, v := range seen {
			branchSeen[k] = v
		}

		for _, name := range refNoUDPInbounds(m, groups, inbounds, branchSeen) {
			if !uniq[name] {
				uniq[name] = true
				out = append(out, name)
			}
		}
	}

	return out
}
