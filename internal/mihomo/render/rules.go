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
//   - In Mihomo's tunnel loop (tunnel/tunnel.go), a top-level rule is skipped
//     (`continue GetRules`) in two situations that look identical to subsequent rules:
//     (1) a UDP packet hits a proxy with `udp: false`, or (2) a group's selected member
//     resolves to `PASS`.
//   - For normal rules, subgen appends an adjacent UDP REJECT guard right after the rule
//     to prevent unsupported UDP from leaking into later rules or implicit DIRECT.
//   - For rules targeting a PASS-reachable group (e.g. an upper MATCH toggle or a Google
//     toggle with "No = PASS"), an adjacent UDP REJECT guard would drop all UDP whenever
//     PASS is selected, so buildRules skips the adjacent guard.
//   - To still block unsupported UDP when a non-PASS aliased group option is chosen inside
//     such a PASS-capable select group, buildGroups renders that aliased member as a
//     Mihomo `type: rematch` proxy (Mihomo >= 1.19.28) pointing to a dedicated sub-rule
//     `[MATCH,<target>, NETWORK,UDP,REJECT]`. Unlike `SUB-RULE` (which returns the adapter
//     name back to the outer loop before checking SupportUDP), `rematch` restarts the
//     tunnel loop directly on the target sub-rule so `!SupportUDP()` falls straight into
//     `NETWORK,UDP,REJECT` while `PASS` still executes `continue GetRules` in the main rules.
//   - Trade-off: unaliased group members or direct inbounds inside a PASS-capable group
//     cannot be replaced with a distinct rematch proxy name without breaking display names
//     or live group proxy-providers, so their `udp: false` UDP falls through to later rules.
//
// Implemented as reverse BFS from groups with a direct PolicyPass member so it runs in
// O(V+E), avoids recursion, and remains exact even if called on unvalidated cyclic graphs.
func computePassGroups(groups []mihomo.ProxyGroup) map[int64]bool {
	parents := make(map[int64][]int64, len(groups))
	canPass := make(map[int64]bool, len(groups))
	queue := make([]int64, 0, len(groups))

	for _, g := range groups {
		for _, m := range g.Members {
			if m.Kind == mihomo.PolicyPass && !canPass[g.ID] {
				canPass[g.ID] = true
				queue = append(queue, g.ID)
			}

			if m.Kind == mihomo.PolicyGroup && m.GroupID != nil {
				parents[*m.GroupID] = append(parents[*m.GroupID], g.ID)
			}
		}
	}

	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]

		for _, parentID := range parents[cur] {
			if !canPass[parentID] {
				canPass[parentID] = true
				queue = append(queue, parentID)
			}
		}
	}

	return canPass
}

// rematchGuardPool synthesizes Mihomo `type: rematch` proxies (Mihomo >= 1.19.28) and
// their backing `udp-guard-rematch-N` sub-rules for aliased non-PASS group members inside
// PASS-capable select groups when BlockUnsupportedUDP is enabled.
//
// Each distinct target group shares one sub-rule (`MATCH,<target>`, `NETWORK,UDP,REJECT`);
// each aliased member becomes a top-level `proxies:` entry with `name: <alias>` so the
// parent select group displays the operator's alias directly with no extra hidden wrapper.
type rematchGuardPool struct {
	proxies         []map[string]any
	subRules        map[string][]string
	subRuleByTarget map[string]string
	seenAliases     map[string]bool
}

func newRematchGuardPool() *rematchGuardPool {
	return &rematchGuardPool{
		subRules:        make(map[string][]string),
		subRuleByTarget: make(map[string]string),
		seenAliases:     make(map[string]bool),
	}
}

func (p *rematchGuardPool) add(alias, targetGroup string) string {
	if p.seenAliases[alias] {
		return alias
	}

	srName, ok := p.subRuleByTarget[targetGroup]
	if !ok {
		srName = "udp-guard-rematch-" + strconv.Itoa(len(p.subRules)+1)
		p.subRuleByTarget[targetGroup] = srName
		p.subRules[srName] = []string{
			"MATCH," + targetGroup,
			"NETWORK,UDP,REJECT",
		}
	}

	p.seenAliases[alias] = true
	p.proxies = append(p.proxies, map[string]any{
		"name":            alias,
		"type":            "rematch",
		"target-sub-rule": srName,
	})

	return alias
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
