package mihomo

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// errorChecks is the ordered registry of in-memory validation checks executed by CollectErrors.
var errorChecks = []Check{
	{Name: "aliases_syntax", Run: checkAliasesSyntax},
	{Name: "profile", Run: checkProfileErrors},
	{Name: "groups", Run: checkGroupErrors},
	{Name: "rules", Run: checkRuleErrors},
	{Name: "providers", Run: checkProviderErrors},
	{Name: "base_yaml", Run: checkBaseYAMLErrors},
}

// CollectErrors runs all in-memory validators across every config section without
// stopping at the first error so callers (Admin UI, MCP) see every issue at once.
func CollectErrors(d ConfigDraft) []Diagnostic {
	return runRegistry(errorChecks, d, nil)
}

func checkAliasesSyntax(d ConfigDraft, _ map[int64]InboundInfo) []Diagnostic {
	var out []Diagnostic

	// Sort keys for deterministic output.
	ids := make([]int64, 0, len(d.InboundAliases))
	for id := range d.InboundAliases {
		ids = append(ids, id)
	}

	slices.Sort(ids)

	for _, id := range ids {
		name := d.InboundAliases[id]
		if id <= 0 {
			out = append(out, newDiagnostic(SectionAliases, codeInboundAliasRef, nil))

			continue
		}

		trimmed := strings.TrimSpace(name)
		if trimmed == "" || strings.ContainsAny(trimmed, ",") || strings.IndexFunc(trimmed, isControl) >= 0 {
			out = append(out, newDiagnostic(SectionAliases, codeInboundAliasInvalid, nil))
		}
	}

	return out
}

func checkProfileErrors(d ConfigDraft, _ map[int64]InboundInfo) []Diagnostic {
	var out []Diagnostic

	p := d.Profile

	if p.Title == "" {
		out = append(out, newDiagnostic(SectionProfile, codeProfileTitleEmpty, nil))
	} else if strings.IndexFunc(p.Title, isControl) >= 0 {
		out = append(out, newDiagnostic(SectionProfile, codeProfileTitleInvalid, nil))
	}

	if p.Filename == "" {
		out = append(out, newDiagnostic(SectionProfile, codeProfileFilenameEmpty, nil))
	} else if strings.ContainsAny(p.Filename, `/\`) || strings.IndexFunc(p.Filename, isControl) >= 0 {
		out = append(out, newDiagnostic(SectionProfile, codeProfileFilenameInvalid, nil))
	}

	if p.UpdateInterval < 1 {
		out = append(out, newDiagnostic(SectionProfile, codeProfileUpdateInterval, nil))
	}

	if p.ProxiesInterval < 1 {
		out = append(out, newDiagnostic(SectionProfile, codeProfileProxiesInterval, nil))
	}

	return out
}

func checkGroupErrors(d ConfigDraft, _ map[int64]InboundInfo) []Diagnostic {
	var out []Diagnostic

	groups := d.Groups
	seen := make(map[string]bool, len(groups))

	for i, g := range groups {
		idx := i
		label := groupLabel(g.Name, i)

		if g.Name != "" {
			if seen[g.Name] {
				diag := newDiagnostic(SectionGroups, codeGroupNameTaken, map[string]string{"name": g.Name})
				diag.GroupIdx = &idx
				diag.TargetName = g.Name
				diag.ConflictName = g.Name
				out = append(out, diag)
			}

			seen[g.Name] = true
		}

		if err := g.Valid(); err != nil {
			out = append(out, groupErrorDiag(idx, label, g.Name, g.Type, err))
		}

		var hasBadRef bool

		for _, m := range g.Members {
			if err := validateRef(m, len(groups)); err != nil {
				if !hasBadRef {
					hasBadRef = true

					out = append(out, groupErrorDiag(idx, label, g.Name, g.Type, err))
				}
			}
		}
	}

	if cyclicGroups(groups) {
		out = append(out, newDiagnostic(SectionGroups, codeGroupCycle, nil))
	}

	return out
}

func groupErrorDiag(idx int, label, name string, gType ProxyGroupType, err error) Diagnostic {
	code := CodeValidationError
	params := map[string]string{"label": label}

	switch {
	case errors.Is(err, ErrGroupNameEmpty):
		code = codeGroupNameEmpty
	case errors.Is(err, ErrGroupNameInvalid):
		code = codeGroupNameInvalid
	case errors.Is(err, ErrGroupUnknownType):
		code = codeGroupUnknownType
	case errors.Is(err, ErrGroupNoMembers):
		code = codeGroupNoMembers
	case errors.Is(err, ErrGroupFieldNotAllowed):
		code = codeGroupFieldNotAllowed
	case errors.Is(err, ErrGroupURLInvalid):
		code = codeGroupURLInvalid
	case errors.Is(err, ErrGroupIntervalInvalid):
		code = codeGroupIntervalInvalid
	case errors.Is(err, ErrGroupToleranceInvalid):
		code = codeGroupToleranceInvalid
	case errors.Is(err, ErrGroupMultipleDefaults):
		code = codeGroupMultipleDefaults
	case errors.Is(err, ErrGroupInboundBeforeStatic):
		code = codeGroupInboundBeforeStatic
		params["groupType"] = string(gType)
	case errors.Is(err, ErrMemberAliasInvalid):
		code = codeMemberAliasInvalid
	case errors.Is(err, ErrGroupRefRange):
		code = codeGroupRefRange
	case errors.Is(err, ErrBadRef):
		code = codeBadRef
	default:
		params["err"] = err.Error()
	}

	diag := newDiagnostic(SectionGroups, code, params)
	diag.GroupIdx = &idx
	diag.TargetName = name

	return diag
}

func checkRuleErrors(d ConfigDraft, _ map[int64]InboundInfo) []Diagnostic {
	var out []Diagnostic

	numGroups := len(d.Groups)
	numProviders := len(d.Providers)

	for i, r := range d.Rules {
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

	code := CodeValidationError
	params := map[string]string{"label": label}

	switch {
	case errors.Is(err, ErrUnknownRuleType):
		code = codeUnknownRuleType
	case errors.Is(err, ErrRuleValueRequired):
		code = codeRuleValueRequired
	case errors.Is(err, ErrRuleValueInvalid):
		code = codeRuleValueInvalid
	case errors.Is(err, ErrRulePayloadNotAllowed):
		code = codeRulePayloadNotAllowed
	case errors.Is(err, ErrNoResolveUnsupported):
		code = codeNoResolveUnsupported
	case errors.Is(err, ErrProviderRefRange):
		code = codeProviderRefRange
	case errors.Is(err, ErrChildrenNotAllowed):
		code = codeChildrenNotAllowed
	case errors.Is(err, ErrNotArity):
		code = codeNotArity
	case errors.Is(err, ErrLogicalArity):
		code = codeLogicalArity
		params["ruleType"] = string(rt)
	case errors.Is(err, ErrMatchChild):
		code = codeMatchChild
	case errors.Is(err, ErrTargetRequired):
		code = codeTargetRequired
	case errors.Is(err, ErrChildTarget):
		code = codeChildTarget
	case errors.Is(err, ErrRuleDepthExceeded):
		code = codeRuleDepthExceeded
		params["maxDepth"] = strconv.Itoa(maxRuleDepth)
	case errors.Is(err, ErrGroupRefRange):
		code = codeGroupRefRange
	case errors.Is(err, ErrBadRef):
		code = codeBadRef
	default:
		params["err"] = err.Error()
	}

	diag := newDiagnostic(SectionRules, code, params)
	diag.RuleIdx = &idx
	diag.RuleType = string(rt)

	return diag
}

func checkProviderErrors(d ConfigDraft, _ map[int64]InboundInfo) []Diagnostic {
	var out []Diagnostic

	provs := d.Providers
	behaviors := sliceSet(RuleProviderBehaviors())
	formats := sliceSet(RuleProviderFormats())
	seen := make(map[string]bool, len(provs))

	for i, p := range provs {
		idx := i

		label := fmt.Sprintf("Rule-provider #%d", i+1)
		if p.Name != "" {
			label = fmt.Sprintf("Rule-provider %q", p.Name)
		}

		addProviderDiag := func(code string, params map[string]string) {
			diag := newDiagnostic(SectionProviders, code, params)
			diag.ProviderIdx = &idx
			diag.TargetName = p.Name
			out = append(out, diag)
		}

		if p.Name == "" {
			addProviderDiag(codeProviderNameEmpty, map[string]string{"label": label})
		} else {
			if p.Name == "." || p.Name == ".." || strings.ContainsAny(p.Name, `/\,`) || strings.IndexFunc(p.Name, isControl) >= 0 {
				addProviderDiag(codeProviderNameInvalid, map[string]string{"label": label})
			}

			if seen[p.Name] {
				diag := newDiagnostic(SectionProviders, CodeProviderNameTaken, map[string]string{"name": p.Name})
				diag.ProviderIdx = &idx
				diag.TargetName = p.Name
				diag.ConflictName = p.Name
				out = append(out, diag)
			}

			seen[p.Name] = true
		}

		if p.Interval < 1 {
			addProviderDiag(codeProviderIntervalInvalid, map[string]string{"label": label})
		}

		if p.MirrorInterval < 0 {
			addProviderDiag(codeProviderMirrorInterval, map[string]string{"label": label})
		}

		src := p.Source
		if src == "" {
			src = RuleProviderExternal
		}

		switch src {
		case RuleProviderAuthored:
			if p.URL != "" {
				addProviderDiag(codeProviderAuthoredURLSet, map[string]string{"label": label})
			}

			if len(p.Matchers) == 0 {
				addProviderDiag(codeProviderAuthoredNeedsRules, map[string]string{"label": label})
			} else {
				for mi, m := range p.Matchers {
					if err := validateAuthoredMatcher(m); err != nil {
						mIdx := mi
						diag := newDiagnostic(SectionProviders, codeProviderMatcherInvalid, map[string]string{
							"label":      label,
							"matcherNum": strconv.Itoa(mi + 1),
							"err":        err.Error(),
						})
						diag.ProviderIdx = &idx
						diag.RuleIdx = &mIdx
						diag.RuleType = string(m.Type)
						diag.TargetName = p.Name
						out = append(out, diag)
					}
				}
			}
		case RuleProviderExternal:
			if !behaviors[p.Behavior] {
				addProviderDiag(codeProviderBadBehavior, map[string]string{"label": label})
			}

			if !formats[p.Format] {
				addProviderDiag(codeProviderBadFormat, map[string]string{"label": label})
			}

			if p.URL == "" {
				addProviderDiag(codeProviderURLEmpty, map[string]string{"label": label})
			} else if !validHTTPURL(p.URL) {
				addProviderDiag(codeProviderURLInvalid, map[string]string{"label": label})
			}
		default:
			addProviderDiag(codeProviderBadSource, map[string]string{"label": label})
		}
	}

	return out
}

func checkBaseYAMLErrors(d ConfigDraft, _ map[int64]InboundInfo) []Diagnostic {
	base := d.BaseYAML
	if len(base) > maxBaseYAMLBytes {
		return []Diagnostic{newDiagnostic(SectionBaseYAML, codeBaseYAMLTooLarge, nil)}
	}

	var m map[string]any
	if err := yaml.Unmarshal([]byte(base), &m); err != nil {
		return []Diagnostic{newDiagnostic(SectionBaseYAML, codeBaseYAMLInvalid, nil)}
	}

	var forbidden []string

	for _, k := range GeneratedKeys() {
		if _, ok := m[k]; ok {
			forbidden = append(forbidden, k)
		}
	}

	if len(forbidden) > 0 {
		diag := newDiagnostic(SectionBaseYAML, CodeGeneratedKeyPresent, map[string]string{
			"keys": strings.Join(forbidden, ", "),
		})
		diag.Inbounds = forbidden

		return []Diagnostic{diag}
	}

	return nil
}
