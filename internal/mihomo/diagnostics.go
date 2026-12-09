package mihomo

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// DiagnosticSection identifies which config editor section a validation error or
// non-blocking warning belongs to.
type DiagnosticSection string

const (
	SectionAliases   DiagnosticSection = "aliases"
	SectionProfile   DiagnosticSection = "profile"
	SectionGroups    DiagnosticSection = "groups"
	SectionRules     DiagnosticSection = "rules"
	SectionProviders DiagnosticSection = "providers"
	SectionBaseYAML  DiagnosticSection = "baseYAML"
)

// Stable machine-readable diagnostic codes shared by HTTP validation, MCP tools,
// and the Admin SPA.
const (
	CodeNoMatchRule         = "no_match_rule"
	CodeLastRuleNotMatch    = "last_rule_not_match"
	CodeUnreachableAfter    = "unreachable_after_match"
	CodeUDPLeakPassGroup    = "udp_leak_pass_group" //nolint:gosec // Mihomo PASS policy, not a credential.
	CodeUDPLeakPassRule     = "udp_leak_pass_rule"  //nolint:gosec // Mihomo PASS policy, not a credential.
	CodeAliasConflict       = "alias_conflict"
	CodeProviderNameTaken   = "provider_name_taken"
	CodeGeneratedKeyPresent = "generated_key_present"
	CodeValidationError     = "validation_error"
)

// InboundInfo is the minimal inbound projection needed by AnalyzeWarnings so
// internal/mihomo stays decoupled from internal/entity.
type InboundInfo struct {
	ID        int64
	Name      string // effective display name (alias if set, else inbound name)
	UDP       bool
	Available bool // false when scoped to a user who does not have this inbound assigned
}

// Diagnostic is one structured validation error or non-blocking warning.
// Pointer indices are zero-based positions in the corresponding ConfigDraft slices.
type Diagnostic struct {
	Section       DiagnosticSection
	Code          string
	Message       string
	GroupIdx      *int
	MemberIndices []int
	RuleIdx       *int
	ProviderIdx   *int
	RuleType      string
	TargetName    string
	ConflictName  string
	Inbounds      []string
	FallsToDirect bool
}

// CollectErrors runs all in-memory validators across every config section without
// stopping at the first error so callers (Admin UI, MCP) see every issue at once.
func CollectErrors(d ConfigDraft) []Diagnostic {
	var out []Diagnostic

	out = append(out, collectAliasSyntaxErrors(d.InboundAliases)...)
	out = append(out, collectProfileErrors(d.Profile)...)
	out = append(out, collectGroupErrors(d.Groups)...)
	out = append(out, collectRuleErrors(d.Rules, len(d.Groups), len(d.Providers))...)
	out = append(out, collectProviderErrors(d.Providers)...)
	out = append(out, collectBaseYAMLErrors(d.BaseYAML)...)

	return out
}

// AnalyzeWarnings computes non-blocking semantic warnings for a ConfigDraft:
// MATCH rule placement/reachability and PASS + blockUnsupportedUDP + udp:false
// leak paths (scoped to available inbounds). Safe on cyclic or incomplete drafts.
func AnalyzeWarnings(d ConfigDraft, inbounds map[int64]InboundInfo) []Diagnostic {
	var out []Diagnostic

	out = append(out, analyzeMatchWarnings(d.Rules, d.Groups)...)

	if d.Profile.BlockUnsupportedUDP {
		out = append(out, analyzeUDPLeakWarnings(d.Groups, d.Rules, inbounds)...)
	}

	return out
}

func collectAliasSyntaxErrors(aliases map[int64]string) []Diagnostic {
	var out []Diagnostic

	// Sort keys for deterministic output.
	ids := make([]int64, 0, len(aliases))
	for id := range aliases {
		ids = append(ids, id)
	}

	slices.Sort(ids)

	for _, id := range ids {
		name := aliases[id]
		if id <= 0 {
			out = append(out, Diagnostic{
				Section: SectionAliases,
				Code:    "inbound_alias_ref",
				Message: "Each custom inbound name must refer to an existing inbound.",
			})

			continue
		}

		trimmed := strings.TrimSpace(name)
		if trimmed == "" || strings.ContainsAny(trimmed, ",") || strings.IndexFunc(trimmed, isControl) >= 0 {
			out = append(out, Diagnostic{
				Section: SectionAliases,
				Code:    "inbound_alias_invalid",
				Message: "Custom inbound names cannot be empty or contain commas or control characters.",
			})
		}
	}

	return out
}

func collectProfileErrors(p Profile) []Diagnostic {
	var out []Diagnostic

	if p.Title == "" {
		out = append(out, Diagnostic{Section: SectionProfile, Code: "profile_title_empty", Message: "Subscription profile title prefix is required."})
	} else if strings.IndexFunc(p.Title, isControl) >= 0 {
		out = append(out, Diagnostic{Section: SectionProfile, Code: "profile_title_invalid", Message: "Profile title prefix must not contain control characters."})
	}

	if p.Filename == "" {
		out = append(out, Diagnostic{Section: SectionProfile, Code: "profile_filename_empty", Message: "Subscription filename prefix is required."})
	} else if strings.ContainsAny(p.Filename, `/\`) || strings.IndexFunc(p.Filename, isControl) >= 0 {
		out = append(out, Diagnostic{Section: SectionProfile, Code: "profile_filename_invalid", Message: "Filename prefix must not contain path separators or control characters."})
	}

	if p.UpdateInterval < 1 {
		out = append(out, Diagnostic{Section: SectionProfile, Code: "profile_update_interval_invalid", Message: "Profile update interval must be at least 1 hour."})
	}

	if p.ProxiesInterval < 1 {
		out = append(out, Diagnostic{Section: SectionProfile, Code: "profile_proxies_interval_invalid", Message: "Nodes refresh interval must be at least 1 second."})
	}

	return out
}

func collectGroupErrors(groups []GroupDraft) []Diagnostic {
	var out []Diagnostic

	seen := make(map[string]bool, len(groups))

	for i, g := range groups {
		idx := i
		label := groupLabel(g.Name, i)

		if g.Name != "" {
			if seen[g.Name] {
				out = append(out, Diagnostic{
					Section:      SectionGroups,
					Code:         "group_name_taken",
					Message:      fmt.Sprintf("Duplicate proxy-group name %q.", g.Name),
					GroupIdx:     &idx,
					TargetName:   g.Name,
					ConflictName: g.Name,
				})
			}

			seen[g.Name] = true
		}

		if err := g.Valid(); err != nil {
			out = append(out, groupErrorDiag(idx, label, g.Name, err))
		}

		var hasBadRef bool

		for _, m := range g.Members {
			if err := validateRef(m, len(groups)); err != nil {
				if !hasBadRef {
					hasBadRef = true

					out = append(out, groupErrorDiag(idx, label, g.Name, err))
				}
			}
		}
	}

	if cyclicGroups(groups) {
		out = append(out, Diagnostic{
			Section: SectionGroups,
			Code:    "group_cycle",
			Message: "Proxy-groups form a cyclic reference.",
		})
	}

	return out
}

func groupErrorDiag(idx int, label, name string, err error) Diagnostic {
	d := Diagnostic{
		Section:    SectionGroups,
		GroupIdx:   &idx,
		TargetName: name,
	}

	switch {
	case errors.Is(err, ErrGroupNameEmpty):
		d.Code = "group_name_empty"
		d.Message = fmt.Sprintf("%s: name is required.", label)
	case errors.Is(err, ErrGroupNameInvalid):
		d.Code = "group_name_invalid"
		d.Message = fmt.Sprintf("%s: name must not be reserved or contain /, \\, commas, or control characters.", label)
	case errors.Is(err, ErrGroupUnknownType):
		d.Code = "group_unknown_type"
		d.Message = fmt.Sprintf("%s: unknown proxy-group type.", label)
	case errors.Is(err, ErrGroupNoMembers):
		d.Code = "group_no_members"
		d.Message = fmt.Sprintf("%s: add at least one member.", label)
	case errors.Is(err, ErrGroupFieldNotAllowed):
		d.Code = "group_field_not_allowed"
		d.Message = fmt.Sprintf("%s: sets a field that does not apply to its group type.", label)
	case errors.Is(err, ErrGroupURLInvalid):
		d.Code = "group_url_invalid"
		d.Message = fmt.Sprintf("%s: health-check URL must be http(s):// without credentials.", label)
	case errors.Is(err, ErrGroupIntervalInvalid):
		d.Code = "group_interval_invalid"
		d.Message = fmt.Sprintf("%s: health-check interval must be at least 1 second.", label)
	case errors.Is(err, ErrGroupToleranceInvalid):
		d.Code = "group_tolerance_invalid"
		d.Message = fmt.Sprintf("%s: tolerance cannot be negative.", label)
	case errors.Is(err, ErrGroupMultipleDefaults):
		d.Code = "group_multiple_defaults"
		d.Message = fmt.Sprintf("%s: select at most one default member.", label)
	case errors.Is(err, ErrMemberAliasInvalid):
		d.Code = "member_alias_invalid"
		d.Message = fmt.Sprintf("%s: member alias must not contain commas or control characters.", label)
	case errors.Is(err, ErrGroupRefRange):
		d.Code = "group_ref_range"
		d.Message = fmt.Sprintf("%s: references a removed or missing group.", label)
	case errors.Is(err, ErrBadRef):
		d.Code = "bad_ref"
		d.Message = fmt.Sprintf("%s: contains an invalid member target.", label)
	default:
		d.Code = CodeValidationError
		d.Message = fmt.Sprintf("%s: %s.", label, err.Error())
	}

	return d
}

func collectRuleErrors(rules []RuleDraft, numGroups, numProviders int) []Diagnostic {
	var out []Diagnostic

	for i, r := range rules {
		idx := i
		if err := validateRule(r, true, 1, numGroups, numProviders); err != nil {
			out = append(out, ruleErrorDiag(idx, r.Type, err))
		}
	}

	return out
}

func ruleErrorDiag(idx int, rt RuleType, err error) Diagnostic {
	label := fmt.Sprintf("Rule #%d", idx+1)
	if rt != "" {
		label = fmt.Sprintf("Rule #%d (%s)", idx+1, rt)
	}

	d := Diagnostic{
		Section:  SectionRules,
		RuleIdx:  &idx,
		RuleType: string(rt),
	}

	switch {
	case errors.Is(err, ErrUnknownRuleType):
		d.Code = "unknown_rule_type"
		d.Message = fmt.Sprintf("%s: unknown rule type.", label)
	case errors.Is(err, ErrRuleValueRequired):
		d.Code = "rule_value_required"
		d.Message = fmt.Sprintf("%s: value is required.", label)
	case errors.Is(err, ErrRuleValueInvalid):
		d.Code = "rule_value_invalid"
		d.Message = fmt.Sprintf("%s: value is invalid for this rule type.", label)
	case errors.Is(err, ErrRulePayloadNotAllowed):
		d.Code = "rule_payload_not_allowed"
		d.Message = fmt.Sprintf("%s: this rule type does not accept a value.", label)
	case errors.Is(err, ErrNoResolveUnsupported):
		d.Code = "no_resolve_unsupported"
		d.Message = fmt.Sprintf("%s: no-resolve is not supported on this rule type.", label)
	case errors.Is(err, ErrProviderRefRange):
		d.Code = "provider_ref_range"
		d.Message = fmt.Sprintf("%s: RULE-SET has no valid rule-provider selected.", label)
	case errors.Is(err, ErrChildrenNotAllowed):
		d.Code = "children_not_allowed"
		d.Message = fmt.Sprintf("%s: nested rules are only allowed on logical rules (AND/OR/NOT).", label)
	case errors.Is(err, ErrNotArity):
		d.Code = "not_arity"
		d.Message = fmt.Sprintf("%s: NOT must contain exactly 1 nested rule.", label)
	case errors.Is(err, ErrLogicalArity):
		d.Code = "logical_arity"
		d.Message = fmt.Sprintf("%s: %s must contain at least 2 nested rules.", label, rt)
	case errors.Is(err, ErrMatchChild):
		d.Code = "match_child"
		d.Message = fmt.Sprintf("%s: MATCH cannot be used as a nested rule.", label)
	case errors.Is(err, ErrTargetRequired):
		d.Code = "target_required"
		d.Message = fmt.Sprintf("%s: target is required.", label)
	case errors.Is(err, ErrChildTarget):
		d.Code = "child_target"
		d.Message = fmt.Sprintf("%s: nested rules must not have a target.", label)
	case errors.Is(err, ErrRuleDepthExceeded):
		d.Code = "rule_depth_exceeded"
		d.Message = fmt.Sprintf("%s: logical rule nesting depth exceeds the limit (max %d).", label, maxRuleDepth)
	case errors.Is(err, ErrGroupRefRange):
		d.Code = "group_ref_range"
		d.Message = fmt.Sprintf("%s: target references a removed or missing group.", label)
	case errors.Is(err, ErrBadRef):
		d.Code = "bad_ref"
		d.Message = fmt.Sprintf("%s: invalid routing target.", label)
	default:
		d.Code = CodeValidationError
		d.Message = fmt.Sprintf("%s: %s.", label, err.Error())
	}

	return d
}

func collectProviderErrors(provs []RuleProvider) []Diagnostic {
	var out []Diagnostic

	behaviors := sliceSet(RuleProviderBehaviors())
	formats := sliceSet(RuleProviderFormats())
	seen := make(map[string]bool, len(provs))

	for i, p := range provs {
		idx := i

		label := fmt.Sprintf("Rule-provider #%d", i+1)
		if p.Name != "" {
			label = fmt.Sprintf("Rule-provider %q", p.Name)
		}

		if p.Name == "" {
			out = append(out, Diagnostic{Section: SectionProviders, Code: "provider_name_empty", Message: fmt.Sprintf("%s: name is required.", label), ProviderIdx: &idx})
		} else {
			if p.Name == "." || p.Name == ".." || strings.ContainsAny(p.Name, `/\,`) || strings.IndexFunc(p.Name, isControl) >= 0 {
				out = append(out, Diagnostic{Section: SectionProviders, Code: "provider_name_invalid", Message: fmt.Sprintf("%s: name contains forbidden characters.", label), ProviderIdx: &idx, TargetName: p.Name})
			}

			if seen[p.Name] {
				out = append(out, Diagnostic{Section: SectionProviders, Code: CodeProviderNameTaken, Message: fmt.Sprintf("Duplicate rule-provider name %q.", p.Name), ProviderIdx: &idx, TargetName: p.Name, ConflictName: p.Name})
			}

			seen[p.Name] = true
		}

		if p.Interval < 1 {
			out = append(out, Diagnostic{Section: SectionProviders, Code: "provider_interval_invalid", Message: fmt.Sprintf("%s: refresh interval must be at least 1 second.", label), ProviderIdx: &idx, TargetName: p.Name})
		}

		if p.MirrorInterval < 0 {
			out = append(out, Diagnostic{Section: SectionProviders, Code: "provider_mirror_interval_invalid", Message: fmt.Sprintf("%s: mirror interval cannot be negative.", label), ProviderIdx: &idx, TargetName: p.Name})
		}

		src := p.Source
		if src == "" {
			src = RuleProviderExternal
		}

		switch src {
		case RuleProviderAuthored:
			if p.URL != "" {
				out = append(out, Diagnostic{Section: SectionProviders, Code: "provider_authored_url_set", Message: fmt.Sprintf("%s: authored rule-provider must not set a URL.", label), ProviderIdx: &idx, TargetName: p.Name})
			}

			if len(p.Matchers) == 0 {
				out = append(out, Diagnostic{Section: SectionProviders, Code: "provider_authored_needs_matchers", Message: fmt.Sprintf("%s: add at least one rule.", label), ProviderIdx: &idx, TargetName: p.Name})
			} else {
				for mi, m := range p.Matchers {
					if err := validateAuthoredMatcher(m); err != nil {
						mIdx := mi
						out = append(out, Diagnostic{Section: SectionProviders, Code: "provider_matcher_invalid", Message: fmt.Sprintf("%s, rule #%d: %s.", label, mi+1, err.Error()), ProviderIdx: &idx, RuleIdx: &mIdx, RuleType: string(m.Type), TargetName: p.Name})
					}
				}
			}
		case RuleProviderExternal:
			if !behaviors[p.Behavior] {
				out = append(out, Diagnostic{Section: SectionProviders, Code: "provider_bad_behavior", Message: fmt.Sprintf("%s: unknown behavior.", label), ProviderIdx: &idx, TargetName: p.Name})
			}

			if !formats[p.Format] {
				out = append(out, Diagnostic{Section: SectionProviders, Code: "provider_bad_format", Message: fmt.Sprintf("%s: unknown format.", label), ProviderIdx: &idx, TargetName: p.Name})
			}

			if p.URL == "" {
				out = append(out, Diagnostic{Section: SectionProviders, Code: "provider_url_empty", Message: fmt.Sprintf("%s: enter a source URL.", label), ProviderIdx: &idx, TargetName: p.Name})
			} else if !validHTTPURL(p.URL) {
				out = append(out, Diagnostic{Section: SectionProviders, Code: "provider_url_invalid", Message: fmt.Sprintf("%s: enter a valid http(s):// source URL without credentials.", label), ProviderIdx: &idx, TargetName: p.Name})
			}
		default:
			out = append(out, Diagnostic{Section: SectionProviders, Code: "provider_bad_source", Message: fmt.Sprintf("%s: unknown provider source.", label), ProviderIdx: &idx, TargetName: p.Name})
		}
	}

	return out
}

func collectBaseYAMLErrors(base string) []Diagnostic {
	if len(base) > maxBaseYAMLBytes {
		return []Diagnostic{{Section: SectionBaseYAML, Code: "base_yaml_too_large", Message: "Base YAML exceeds the 256 KB size limit."}}
	}

	var m map[string]any
	if err := yaml.Unmarshal([]byte(base), &m); err != nil {
		return []Diagnostic{{Section: SectionBaseYAML, Code: "base_yaml_invalid", Message: "Base YAML syntax is invalid."}}
	}

	var forbidden []string

	for _, k := range GeneratedKeys() {
		if _, ok := m[k]; ok {
			forbidden = append(forbidden, k)
		}
	}

	if len(forbidden) > 0 {
		return []Diagnostic{{
			Section:  SectionBaseYAML,
			Code:     CodeGeneratedKeyPresent,
			Message:  fmt.Sprintf("Base YAML must not define generated sections: %s.", strings.Join(forbidden, ", ")),
			Inbounds: forbidden,
		}}
	}

	return nil
}

func analyzeMatchWarnings(rules []RuleDraft, groups []GroupDraft) []Diagnostic {
	var out []Diagnostic

	hasMatch := false

	for _, r := range rules {
		if r.Type.IsMatch() {
			hasMatch = true
			break
		}
	}

	if !hasMatch {
		return []Diagnostic{{
			Section: SectionRules,
			Code:    CodeNoMatchRule,
			Message: "No MATCH rule — add a catch-all at the end.",
		}}
	}

	lastIdx := len(rules) - 1
	if !rules[lastIdx].Type.IsMatch() {
		idx := lastIdx
		out = append(out, Diagnostic{
			Section: SectionRules,
			Code:    CodeLastRuleNotMatch,
			Message: "Last rule is not MATCH — unmatched traffic will fall back to DIRECT.",
			RuleIdx: &idx,
		})
	}

	for i, r := range rules {
		if !r.Type.IsMatch() || i == lastIdx {
			continue
		}

		if r.Target == nil || refCanPass(*r.Target, groups, map[int]bool{}) {
			continue
		}

		idx := i
		out = append(out, Diagnostic{
			Section:    SectionRules,
			Code:       CodeUnreachableAfter,
			Message:    fmt.Sprintf("Rule #%d (MATCH): rules below it will be unreachable unless the target can return PASS.", i+1),
			RuleIdx:    &idx,
			RuleType:   string(r.Type),
			TargetName: refLabel(*r.Target, groups),
		})
	}

	return out
}

func analyzeUDPLeakWarnings(groups []GroupDraft, rules []RuleDraft, inbounds map[int64]InboundInfo) []Diagnostic {
	if len(inbounds) == 0 {
		return nil
	}

	var out []Diagnostic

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

		gName := strings.TrimSpace(g.Name)
		if gName == "" {
			gName = fmt.Sprintf("Group #%d", i+1)
		}

		out = append(out, Diagnostic{
			Section:       SectionGroups,
			Code:          CodeUDPLeakPassGroup,
			Message:       fmt.Sprintf("Group %q combines PASS with UDP-unsupported inbound(s) (%s): rules targeting it skip the generated UDP guard.", gName, strings.Join(names, ", ")),
			GroupIdx:      &idx,
			MemberIndices: leakingMembers,
			TargetName:    gName,
			Inbounds:      names,
		})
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

		out = append(out, Diagnostic{
			Section:       SectionRules,
			Code:          CodeUDPLeakPassRule,
			Message:       fmt.Sprintf("Rule #%d (%s → %q): UDP guard is skipped because the target can PASS — UDP on %s will fall through to %s.", i+1, r.Type, targetName, strings.Join(names, ", "), dest),
			RuleIdx:       &idx,
			RuleType:      string(r.Type),
			TargetName:    targetName,
			Inbounds:      names,
			FallsToDirect: fallsToDirect,
		})
	}

	return out
}

func refCanPass(ref RefDraft, groups []GroupDraft, seen map[int]bool) bool {
	if ref.Kind == PolicyPass {
		return true
	}

	if ref.Kind != PolicyGroup || ref.GroupIdx == nil {
		return false
	}

	idx := *ref.GroupIdx
	if idx < 0 || idx >= len(groups) || seen[idx] {
		return false
	}

	seen[idx] = true
	for _, m := range groups[idx].Members {
		if refCanPass(m, groups, seen) {
			return true
		}
	}

	return false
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

func groupLabel(name string, idx int) string {
	trimmed := strings.TrimSpace(name)
	if trimmed != "" {
		return fmt.Sprintf("Group %q", trimmed)
	}

	return fmt.Sprintf("Group #%d", idx+1)
}

func refLabel(ref RefDraft, groups []GroupDraft) string {
	if ref.Kind == PolicyGroup && ref.GroupIdx != nil {
		idx := *ref.GroupIdx
		if idx >= 0 && idx < len(groups) {
			if name := strings.TrimSpace(groups[idx].Name); name != "" {
				return name
			}

			return fmt.Sprintf("Group #%d", idx+1)
		}
	}

	return strings.ToUpper(string(ref.Kind))
}
