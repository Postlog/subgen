package render

import (
	"log/slog"
	"strconv"
	"strings"

	"github.com/postlog/subgen/internal/mihomo"
)

// computePassGroups reports, for each group ID, whether the group directly or
// transitively contains a PolicyPass member.
//
// Why this matters for BlockUnsupportedUDP:
//   - When a rule targets a proxy with udp: false, Mihomo skips the rule and continues
//     down the rules list, so subgen appends an adjacent UDP REJECT guard to prevent
//     unsupported UDP from leaking into later rules or implicit DIRECT.
//   - When a rule targets a group whose selected member resolves to PASS, Mihomo ALSO
//     skips the rule and continues down the rules list — for BOTH TCP and UDP. An
//     adjacent UDP REJECT guard would silently drop all UDP whenever PASS is selected
//     (e.g., an upper MATCH toggle that falls through to regular rules when disabled).
//   - Skipping UDP-guard emission on PASS-reachable groups preserves PASS fallthrough
//     for both TCP and UDP while keeping UDP guards active on every non-PASS rule.
func computePassGroups(groups []mihomo.ProxyGroup) map[int64]bool {
	byID := make(map[int64]mihomo.ProxyGroup, len(groups))
	for _, g := range groups {
		byID[g.ID] = g
	}

	memo := make(map[int64]bool, len(groups))

	var visit func(id int64) bool

	visit = func(id int64) bool {
		if v, ok := memo[id]; ok {
			return v
		}

		// Pre-mark false to guard against cycles if called on unvalidated input.
		memo[id] = false

		for _, m := range byID[id].Members {
			if m.Kind == mihomo.PolicyPass ||
				(m.Kind == mihomo.PolicyGroup && m.GroupID != nil && visit(*m.GroupID)) {
				memo[id] = true
				return true
			}
		}

		return false
	}

	for _, g := range groups {
		visit(g.ID)
	}

	return memo
}

// buildRules renders the routing rules as mihomo rule lines for one subscriber. Line
// shape: MATCHER,TARGET[,no-resolve], where MATCHER is TYPE[,VALUE] for a plain rule,
// RULE-SET,<provider name> for a rule-set, or TYPE,((c1),(c2),…) for a logical rule
// (AND/OR/NOT). For RULE-SET the value is the provider name, resolved from the id.
//
// A rule whose target is a per-client inbound the subscriber lacks is the one EXPECTED
// miss — it is dropped silently (per-subscriber filtering). When the subscriber DOES have
// that inbound, a hidden select wrapper group backed by /proxies/inbounds/{id} is
// synthesized so Mihomo rules never target a proxy-provider item directly and live edits
// propagate without a profile reload.
func buildRules(rules []mihomo.RoutingRule, res entityNameResolver, o Options, wrappers *inboundWrapperPool, passGroups map[int64]bool) ([]string, map[string][]string) {
	subRules := make(map[string][]string)
	out := make([]string, 0, len(rules))

	for _, rule := range rules {
		// Only top-level rules are iterated here; a top-level rule always has a target
		// (validation guarantees it). A nil target is stored corruption — drop and log.
		if rule.Target == nil {
			slog.Error("render: top-level rule has no target", "subID", res.subID, "ruleType", rule.Type.String())
			continue
		}

		target, ok := res.resolve(*rule.Target)
		if !ok {
			if rule.Target.Kind != mihomo.PolicyInbound {
				slog.Error("render: rule target did not resolve",
					"subID", res.subID, "ruleType", rule.Type.String(), "kind", string(rule.Target.Kind))
			}

			continue
		}

		matcher, ok := renderMatcher(rule, res)
		if !ok {
			continue // a RULE-SET provider did not resolve (logged inside) → drop the rule
		}

		if rule.Target.Kind == mihomo.PolicyInbound && rule.Target.InboundID != nil {
			target = wrappers.ensure(*rule.Target.InboundID)
		}

		line := matcher + "," + target
		if rule.NoResolve != nil && *rule.NoResolve {
			line += ",no-resolve"
		}

		out = append(out, line)

		if !o.BlockUnsupportedUDP || (rule.Target.Kind != mihomo.PolicyInbound && rule.Target.Kind != mihomo.PolicyGroup) {
			continue
		}

		// Do not emit an adjacent UDP REJECT guard when the target group can resolve to
		// PASS; otherwise a selected PASS would hit the guard and drop all UDP packets
		// instead of continuing to rules below (see computePassGroups).
		if rule.Target.Kind == mihomo.PolicyGroup && rule.Target.GroupID != nil && passGroups[*rule.Target.GroupID] {
			continue
		}

		switch {
		case rule.Type.IsMatch():
			out = append(out, "NETWORK,UDP,REJECT")
		case rule.NoResolve != nil && *rule.NoResolve:
			// Keep no-resolve on the original IP or provider matcher.
			name := "udp-guard-" + strconv.Itoa(len(subRules)+1)
			subRules[name] = []string{matcher + ",REJECT,no-resolve"}
			out = append(out, "SUB-RULE,(NETWORK,UDP),"+name)
		default:
			out = append(out, "AND,((NETWORK,UDP),("+matcher+")),REJECT")
		}
	}

	return out, subRules
}

// renderMatcher renders a rule's (or a sub-rule's) matcher WITHOUT the target: "MATCH"
// for the catch-all, "TYPE,VALUE" for a plain matcher, "RULE-SET,<name>" for a rule-set
// (name resolved from the provider id), and "TYPE,((c1),(c2),…)" for a logical type —
// each child wrapped in parentheses along with its options. It returns
// false only when a RULE-SET's provider id does not resolve (a stored-config error,
// logged) so the whole rule is dropped. Sub-rules never reference per-client inbounds
// (they are matchers, not policy targets), so they cause no per-subscriber drop.
func renderMatcher(r mihomo.RoutingRule, res entityNameResolver) (string, bool) {
	switch {
	case r.Type.IsLogical():
		parts := make([]string, 0, len(r.Children))

		for _, c := range r.Children {
			s, ok := renderMatcher(c, res)
			if !ok {
				return "", false
			}

			if c.NoResolve != nil && *c.NoResolve {
				s += ",no-resolve"
			}

			parts = append(parts, "("+s+")")
		}

		return r.Type.String() + ",(" + strings.Join(parts, ",") + ")", true
	case r.Type.TakesProvider(): // RULE-SET: payload is the provider name (from id)
		if r.ProviderID == nil {
			slog.Error("render: RULE-SET has no provider id", "subID", res.subID, "ruleType", r.Type.String())
			return "", false
		}

		name, ok := res.providerName[*r.ProviderID]
		if !ok {
			slog.Error("render: RULE-SET provider id did not resolve", "subID", res.subID, "providerID", *r.ProviderID)
			return "", false
		}

		return r.Type.String() + "," + name, true
	case r.Value != nil:
		return r.Type.String() + "," + *r.Value, true
	default: // MATCH (no payload)
		return r.Type.String(), true
	}
}
