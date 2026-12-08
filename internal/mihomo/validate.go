package mihomo

import (
	"fmt"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	maxBaseYAMLBytes = 256 << 10 // 256 KiB
	maxRuleDepth     = 8
)

// ValidateDraft runs all in-memory validators on a decoded ConfigDraft in canonical order.
// Both HTTP config_save and service/mihomocfg call this single entry point (DRY).
func ValidateDraft(d ConfigDraft) error {
	if err := ValidateBaseYAML(d.BaseYAML); err != nil {
		return err
	}

	if err := ValidateProxyGroups(d.Groups); err != nil {
		return err
	}

	if err := ValidateRoutingRules(d.Rules, len(d.Groups), len(d.Providers)); err != nil {
		return err
	}

	if err := ValidateRuleProviders(d.Providers); err != nil {
		return err
	}

	if err := ValidateUDPGuards(d); err != nil {
		return err
	}

	if err := ValidateProfile(d.Profile); err != nil {
		return err
	}

	for id, name := range d.InboundAliases {
		if id <= 0 {
			return ErrInboundAliasRef
		}

		trimmed := strings.TrimSpace(name)
		if trimmed == "" || strings.ContainsAny(trimmed, ",") || strings.IndexFunc(trimmed, isControl) >= 0 {
			return ErrInboundAliasInvalid
		}
	}

	return nil
}

// ValidateBaseYAML checks the operator's base YAML parses and carries no generated
// section (subgen injects proxies/proxy-groups/rules/rule-providers itself).
func ValidateBaseYAML(base string) error {
	if len(base) > maxBaseYAMLBytes {
		return ErrBaseYAMLTooLarge
	}

	var m map[string]any
	if err := yaml.Unmarshal([]byte(base), &m); err != nil {
		return fmt.Errorf("%w: %v", ErrBaseYAMLInvalid, err)
	}

	for _, k := range GeneratedKeys() {
		if _, ok := m[k]; ok {
			return ErrGeneratedKeyPresent
		}
	}

	return nil
}

// ValidateProxyGroups validates each group's intra-group invariant (GroupDraft.Valid:
// name, type, members, field applicability), then the cross-group checks: name
// uniqueness, every member ref well-formed and in range, and an acyclic group→group
// graph. Group refs use array indices.
func ValidateProxyGroups(groups []GroupDraft) error {
	seen := map[string]bool{}

	for _, g := range groups {
		if err := g.Valid(); err != nil {
			return err
		}

		if seen[g.Name] {
			return ErrGroupNameTaken
		}

		seen[g.Name] = true

		for _, m := range g.Members {
			if err := validateRef(m, len(groups)); err != nil {
				return err
			}
		}
	}

	if cyclicGroups(groups) {
		return ErrGroupCycle
	}

	return nil
}

// ValidateRoutingRules validates each top-level rule and its subtree (RuleDraft is
// recursive), then the one cross-rule check: MATCH (if present) is last. A logical rule's
// sub-rules (Children) are validated recursively as sub-rules (no target, no MATCH).
func ValidateRoutingRules(rules []RuleDraft, numGroups, numProviders int) error {
	for i, rule := range rules {
		if err := validateRule(rule, true, 1, numGroups, numProviders); err != nil {
			return err
		}

		if rule.Type.IsMatch() && i != len(rules)-1 {
			return ErrMatchNotLast
		}
	}

	return nil
}

// validateRule validates one rule node and its subtree. top reports whether it is a
// top-level rule (which must carry a target) vs a sub-rule (a Child of a logical rule,
// which must not). It checks the per-type invariant (RuleDraft.Valid), nesting depth,
// positional rules (target presence/range and MATCH placement), the RULE-SET provider
// index range, and — for a logical rule — the child arity and each child recursively.
func validateRule(r RuleDraft, top bool, depth, numGroups, numProviders int) error {
	if depth > maxRuleDepth {
		return ErrRuleDepthExceeded
	}

	if err := r.Valid(); err != nil {
		return err
	}

	// Target presence is positional: a top-level rule has one (in range), a sub-rule none.
	switch {
	case top && r.Target == nil:
		return ErrTargetRequired
	case !top && r.Target != nil:
		return ErrChildTarget
	case top:
		if err := validateRef(*r.Target, numGroups); err != nil {
			return err
		}
	}

	if !top && r.Type.IsMatch() {
		return ErrMatchChild
	}

	// Valid() ensured a RULE-SET carries a provider index; check it is in range.
	if r.Type.TakesProvider() && (*r.ProviderIdx < 0 || *r.ProviderIdx >= numProviders) {
		return ErrProviderRefRange
	}

	if r.Type.IsLogical() {
		if r.Type == RuleNot {
			if len(r.Children) != 1 {
				return ErrNotArity
			}
		} else if len(r.Children) < 2 { // AND / OR
			return ErrLogicalArity
		}

		for _, c := range r.Children {
			if err := validateRule(c, false, depth+1, numGroups, numProviders); err != nil {
				return err
			}
		}
	}

	return nil
}

// ValidateUDPGuards checks a validated rule/group graph. A selected PASS skips
// its rule even for supported UDP, so an adjacent rejection would shadow PASS.
func ValidateUDPGuards(d ConfigDraft) error {
	if !d.Profile.BlockUnsupportedUDP {
		return nil
	}

	seen := make(map[int]bool)

	var visit func(RefDraft) bool

	visit = func(ref RefDraft) bool {
		if ref.Kind == PolicyPass {
			return true
		}

		if ref.GroupIdx == nil || seen[*ref.GroupIdx] {
			return false
		}

		seen[*ref.GroupIdx] = true
		for _, member := range d.Groups[*ref.GroupIdx].Members {
			if visit(member) {
				return true
			}
		}

		return false
	}

	for _, rule := range d.Rules {
		if rule.Target != nil && rule.Target.Kind == PolicyGroup && visit(*rule.Target) {
			return ErrUDPGuardPass
		}
	}

	return nil
}

// ValidateRuleProviders checks each provider per its source. Every provider needs a
// non-empty name. An external provider needs a known behavior and format and a URL. An
// authored provider must carry no URL and at least one valid target-less matcher (leaf or
// logical AND/OR/NOT; never MATCH or RULE-SET). An empty source is treated as external
// for backwards compatibility. Name uniqueness is enforced by the DB constraint.
func ValidateRuleProviders(provs []RuleProvider) error {
	behaviors := sliceSet(RuleProviderBehaviors())
	formats := sliceSet(RuleProviderFormats())

	for _, p := range provs {
		if p.Name == "" {
			return ErrProviderNameEmpty
		}

		if p.Name == "." || p.Name == ".." || strings.ContainsAny(p.Name, `/\,`) || strings.IndexFunc(p.Name, isControl) >= 0 {
			return ErrProviderNameInvalid
		}

		if p.Interval < 1 {
			return ErrProviderIntervalInvalid
		}

		if p.MirrorInterval < 0 {
			return ErrProviderMirrorIntervalInvalid
		}

		src := p.Source
		if src == "" {
			src = RuleProviderExternal
		}

		switch src {
		case RuleProviderAuthored:
			if p.URL != "" {
				return ErrProviderAuthoredURLSet
			}

			if len(p.Matchers) == 0 {
				return ErrProviderAuthoredNeedsMatchers
			}

			for _, m := range p.Matchers {
				if err := validateAuthoredMatcher(m); err != nil {
					return err
				}
			}
		case RuleProviderExternal:
			switch {
			case !behaviors[p.Behavior]:
				return ErrProviderBadBehavior
			case !formats[p.Format]:
				return ErrProviderBadFormat
			case p.URL == "":
				return ErrProviderURLEmpty
			case !validHTTPURL(p.URL):
				return ErrProviderURLInvalid
			}
		default:
			return ErrProviderBadSource
		}
	}

	return nil
}

// validateAuthoredMatcher checks one node of an authored rule-provider's matcher tree.
// Supported IP matchers may set no-resolve at any depth.
func validateAuthoredMatcher(m RoutingRule) error {
	if !m.Type.Valid() {
		return ErrUnknownRuleType
	}

	if m.Type.IsMatch() || m.Type.TakesProvider() {
		return ErrProviderMatcherUnsupported
	}

	if m.Target != nil {
		return ErrChildTarget
	}

	if m.ProviderID != nil {
		return ErrRulePayloadNotAllowed
	}

	if m.NoResolve != nil && *m.NoResolve && !m.Type.SupportsNoResolve() {
		return ErrNoResolveUnsupported
	}

	if m.Type.IsLogical() {
		if m.Value != nil {
			return ErrRulePayloadNotAllowed
		}

		if m.Type == RuleNot {
			if len(m.Children) != 1 {
				return ErrNotArity
			}
		} else if len(m.Children) < 2 {
			return ErrLogicalArity
		}

		for _, c := range m.Children {
			if err := validateAuthoredMatcher(c); err != nil {
				return err
			}
		}

		return nil
	}

	if len(m.Children) != 0 {
		return ErrChildrenNotAllowed
	}

	if m.Value == nil || *m.Value == "" {
		return ErrRuleValueRequired
	}

	if err := validateRuleValue(m.Type, *m.Value); err != nil {
		return err
	}

	return nil
}

// validateRuleValue checks a leaf rule or authored matcher's value: no control characters,
// type-specific syntax for IP/port/network/numeric/regex matchers, and no bare commas on
// non-regex matchers (commas split fields in Mihomo rule lines).
func validateRuleValue(t RuleType, val string) error {
	if strings.IndexFunc(val, isControl) >= 0 {
		return ErrRuleValueInvalid
	}

	switch t {
	case RuleIPCIDR, RuleSrcIPCIDR, RuleIPSuffix, RuleSrcIPSuffix:
		if _, err := netip.ParsePrefix(val); err != nil {
			return ErrRuleValueInvalid
		}
	case RuleIPCIDR6:
		p, err := netip.ParsePrefix(val)
		if err != nil || !p.Addr().Is6() {
			return ErrRuleValueInvalid
		}
	case RuleDstPort, RuleSrcPort, RuleInPort:
		if !validPortExpr(val) {
			return ErrRuleValueInvalid
		}
	case RuleNetwork:
		if !strings.EqualFold(val, "tcp") && !strings.EqualFold(val, "udp") {
			return ErrRuleValueInvalid
		}
	case RuleIPASN, RuleSrcIPASN, RuleUID:
		if _, err := strconv.ParseUint(val, 10, 32); err != nil {
			return ErrRuleValueInvalid
		}
	case RuleDSCP:
		v, err := strconv.ParseUint(val, 10, 8)
		if err != nil || v > 63 {
			return ErrRuleValueInvalid
		}
	case RuleDomainRegex, RuleProcessNameRegex, RuleProcessPathRegex:
		if _, err := regexp.Compile(val); err != nil {
			return ErrRuleValueInvalid
		}
	default:
		if strings.ContainsRune(val, ',') {
			return ErrRuleValueInvalid
		}
	}

	return nil
}

// validPortExpr checks Mihomo port matcher syntax: a port (1..65535), range (lo-hi), or
// slash-separated list of ports/ranges (e.g. "443", "8000-8080", "80/443/8000-8080").
func validPortExpr(s string) bool {
	for _, part := range strings.Split(s, "/") {
		if part == "" {
			return false
		}

		loStr, hiStr, isRange := strings.Cut(part, "-")

		lo, err := strconv.Atoi(loStr)
		if err != nil || lo < 1 || lo > 65535 {
			return false
		}

		if isRange {
			hi, err := strconv.Atoi(hiStr)
			if err != nil || hi < lo || hi > 65535 {
				return false
			}
		}
	}

	return true
}

func validHTTPURL(raw string) bool {
	if strings.IndexFunc(raw, isControl) >= 0 {
		return false
	}

	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.Hostname() == "" || u.User != nil {
		return false
	}

	scheme := strings.ToLower(u.Scheme)

	return scheme == "http" || scheme == "https"
}

// ValidateProfile checks the subscription-profile knobs: a non-empty title, a non-empty
// filename that is safe to place in a Content-Disposition header (no path separators or
// control characters), and a positive update interval. The interval is the Clash
// Profile-Update-Interval hint, which clients read as a whole number of HOURS — so any
// value below 1 is meaningless. Fields arrive trimmed from DecodeConfig.
func ValidateProfile(p Profile) error {
	if p.Title == "" {
		return ErrProfileTitleEmpty
	}

	if strings.IndexFunc(p.Title, isControl) >= 0 {
		return ErrProfileTitleInvalid
	}

	if p.Filename == "" {
		return ErrProfileFilenameEmpty
	}

	if strings.ContainsAny(p.Filename, `/\`) || strings.IndexFunc(p.Filename, isControl) >= 0 {
		return ErrProfileFilenameInvalid
	}

	if p.UpdateInterval < 1 {
		return ErrProfileUpdateIntervalInvalid
	}

	if p.ProxiesInterval < 1 {
		return ErrProfileProxiesIntervalInvalid
	}

	return nil
}

// isControl reports whether r is an ASCII control character (covers CR/LF/TAB and the
// rest), which must not appear in a Content-Disposition filename.
func isControl(r rune) bool { return r < 0x20 || r == 0x7f }

func sliceSet(ss []string) map[string]bool {
	m := make(map[string]bool, len(ss))
	for _, s := range ss {
		m[s] = true
	}

	return m
}

// validateRef checks a save-time ref's internal consistency and that a group ref's
// index is in range.
func validateRef(ref RefDraft, numGroups int) error {
	if err := ref.Valid(); err != nil {
		return err
	}

	if ref.Kind == PolicyGroup {
		if ref.GroupIdx == nil || *ref.GroupIdx < 0 || *ref.GroupIdx >= numGroups {
			return ErrGroupRefRange
		}
	}

	return nil
}

// cyclicGroups reports whether the group→group reference graph (members of kind
// group, by index) contains a cycle.
func cyclicGroups(groups []GroupDraft) bool {
	const (
		white = 0
		gray  = 1
		black = 2
	)

	color := make([]int, len(groups))

	var visit func(i int) bool

	visit = func(i int) bool {
		color[i] = gray

		for _, m := range groups[i].Members {
			if m.Kind != PolicyGroup || m.GroupIdx == nil {
				continue
			}

			j := *m.GroupIdx
			if j < 0 || j >= len(groups) {
				continue
			}

			if color[j] == gray || (color[j] == white && visit(j)) {
				return true
			}
		}

		color[i] = black

		return false
	}

	for i := range groups {
		if color[i] == white && visit(i) {
			return true
		}
	}

	return false
}
