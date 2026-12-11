package mihomo

import (
	"fmt"
	"strings"
)

// DiagnosticSection identifies which config editor section a validation error,
// non-blocking warning, or generated-YAML info indicator belongs to.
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
	// Warning codes.
	CodeNoMatchRule      = "no_match_rule"
	CodeLastRuleNotMatch = "last_rule_not_match"
	CodeUnreachableAfter = "unreachable_after_match"
	CodeUDPLeakPassGroup = "udp_leak_pass_group" //nolint:gosec // Mihomo PASS policy, not a credential.
	CodeUDPLeakPassRule  = "udp_leak_pass_rule"  //nolint:gosec // Mihomo PASS policy, not a credential.

	// Error codes exported for service/HTTP/MCP callers.
	CodeAliasConflict       = "alias_conflict"
	CodeProviderNameTaken   = "provider_name_taken"
	CodeGeneratedKeyPresent = "generated_key_present"
	CodeValidationError     = "validation_error"

	// Info codes (hidden YAML synthesis indicators).
	CodeInfoHiddenGlobal         = "info_hidden_global"
	CodeInfoOrderedWrappersNamed = "info_ordered_wrappers_named"
	CodeInfoOrderedWrappersAnon  = "info_ordered_wrappers_anon"
	CodeInfoStaticAliasWrappers  = "info_static_alias_wrappers"
	CodeInfoDirectInboundWrapper = "info_direct_inbound_wrapper"
	CodeInfoUDPGuardMatch        = "info_udp_guard_match"
	CodeInfoUDPGuardSubRule      = "info_udp_guard_subrule"
	CodeInfoUDPGuardAND          = "info_udp_guard_and"
)

// Internal error codes emitted by errorChecks.
const (
	codeInboundAliasRef             = "inbound_alias_ref"
	codeInboundAliasInvalid         = "inbound_alias_invalid"
	codeProfileTitleEmpty           = "profile_title_empty"
	codeProfileTitleInvalid         = "profile_title_invalid"
	codeProfileFilenameEmpty        = "profile_filename_empty"
	codeProfileFilenameInvalid      = "profile_filename_invalid"
	codeProfileUpdateInterval       = "profile_update_interval_invalid"
	codeProfileProxiesInterval      = "profile_proxies_interval_invalid"
	codeGroupNameTaken              = "group_name_taken"
	codeGroupCycle                  = "group_cycle"
	codeGroupNameEmpty              = "group_name_empty"
	codeGroupNameInvalid            = "group_name_invalid"
	codeGroupUnknownType            = "group_unknown_type"
	codeGroupNoMembers              = "group_no_members"
	codeGroupFieldNotAllowed        = "group_field_not_allowed"
	codeGroupURLInvalid             = "group_url_invalid"
	codeGroupIntervalInvalid        = "group_interval_invalid"
	codeGroupToleranceInvalid       = "group_tolerance_invalid"
	codeGroupMultipleDefaults       = "group_multiple_defaults"
	codeMemberAliasInvalid          = "member_alias_invalid"
	codeGroupRefRange               = "group_ref_range"
	codeBadRef                      = "bad_ref"
	codeUnknownRuleType             = "unknown_rule_type"
	codeRuleValueRequired           = "rule_value_required"
	codeRuleValueInvalid            = "rule_value_invalid"
	codeRulePayloadNotAllowed       = "rule_payload_not_allowed"
	codeNoResolveUnsupported        = "no_resolve_unsupported"
	codeProviderRefRange            = "provider_ref_range"
	codeChildrenNotAllowed          = "children_not_allowed"
	codeNotArity                    = "not_arity"
	codeLogicalArity                = "logical_arity"
	codeMatchChild                  = "match_child"
	codeTargetRequired              = "target_required"
	codeChildTarget                 = "child_target"
	codeRuleDepthExceeded           = "rule_depth_exceeded"
	codeProviderNameEmpty           = "provider_name_empty"
	codeProviderNameInvalid         = "provider_name_invalid"
	codeProviderIntervalInvalid     = "provider_interval_invalid"
	codeProviderMirrorInterval      = "provider_mirror_interval_invalid"
	codeProviderAuthoredURLSet      = "provider_authored_url_set"
	codeProviderAuthoredNeedsRules  = "provider_authored_needs_matchers"
	codeProviderMatcherInvalid      = "provider_matcher_invalid"
	codeProviderBadBehavior         = "provider_bad_behavior"
	codeProviderBadFormat           = "provider_bad_format"
	codeProviderURLEmpty            = "provider_url_empty"
	codeProviderURLInvalid          = "provider_url_invalid"
	codeProviderBadSource           = "provider_bad_source"
	codeBaseYAMLTooLarge            = "base_yaml_too_large"
	codeBaseYAMLInvalid             = "base_yaml_invalid"
)

// InboundInfo is the minimal inbound projection needed by warning and info analyzers so
// internal/mihomo stays decoupled from internal/entity.
type InboundInfo struct {
	ID        int64
	Name      string // effective display name (alias if set, else inbound name)
	UDP       bool
	Available bool // false when scoped to a user who does not have this inbound assigned
}

// Diagnostic is one structured validation error, non-blocking warning, or info indicator.
// Pointer indices are zero-based positions in the corresponding ConfigDraft slices.
type Diagnostic struct {
	Section       DiagnosticSection
	Code          string
	Title         string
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

// Check is a single named diagnostic check registered in an error, warning, or info registry.
type Check struct {
	Name string
	Run  func(d ConfigDraft, inbounds map[int64]InboundInfo) []Diagnostic
}

// MessageTemplate defines the short chip/popover title and detailed description template
// (with {placeholder} tokens) for a single diagnostic code.
type MessageTemplate struct {
	Title    string // short label for pill chip and bold popover heading
	Template string // detailed description template with {placeholder} tokens
}

// messageTemplates is the single source of truth for user-facing diagnostic titles and
// message templates across errors, warnings, and info indicators.
var messageTemplates = map[string]MessageTemplate{
	// Alias errors.
	codeInboundAliasRef: {
		Title:    "Invalid inbound",
		Template: "Each custom inbound name must refer to an existing inbound.",
	},
	codeInboundAliasInvalid: {
		Title:    "Invalid alias",
		Template: "Custom inbound names cannot be empty or contain commas or control characters.",
	},
	CodeAliasConflict: {
		Title:    "Alias conflict",
		Template: "Custom inbound alias {name} conflicts with another name.",
	},

	// Profile errors.
	codeProfileTitleEmpty: {
		Title:    "Required",
		Template: "Subscription profile title prefix is required.",
	},
	codeProfileTitleInvalid: {
		Title:    "Invalid",
		Template: "Profile title prefix must not contain control characters.",
	},
	codeProfileFilenameEmpty: {
		Title:    "Required",
		Template: "Subscription filename prefix is required.",
	},
	codeProfileFilenameInvalid: {
		Title:    "Invalid",
		Template: "Filename prefix must not contain path separators or control characters.",
	},
	codeProfileUpdateInterval: {
		Title:    "Invalid",
		Template: "Profile update interval must be at least 1 hour.",
	},
	codeProfileProxiesInterval: {
		Title:    "Invalid",
		Template: "Nodes refresh interval must be at least 1 second.",
	},

	// Group errors.
	codeGroupNameTaken: {
		Title:    "Duplicate",
		Template: `Duplicate proxy-group name "{name}".`,
	},
	codeGroupCycle: {
		Title:    "Cyclic group",
		Template: "Proxy-groups form a cyclic reference.",
	},
	codeGroupNameEmpty: {
		Title:    "Name required",
		Template: "{label}: name is required.",
	},
	codeGroupNameInvalid: {
		Title:    "Invalid name",
		Template: `{label}: name must not be reserved or contain /, \, commas, or control characters.`,
	},
	codeGroupUnknownType: {
		Title:    "Unknown type",
		Template: "{label}: unknown proxy-group type.",
	},
	codeGroupNoMembers: {
		Title:    "No members",
		Template: "{label}: add at least one member.",
	},
	codeGroupFieldNotAllowed: {
		Title:    "Invalid field",
		Template: "{label}: sets a field that does not apply to its group type.",
	},
	codeGroupURLInvalid: {
		Title:    "Invalid URL",
		Template: "{label}: health-check URL must be http(s):// without credentials.",
	},
	codeGroupIntervalInvalid: {
		Title:    "Invalid interval",
		Template: "{label}: health-check interval must be at least 1 second.",
	},
	codeGroupToleranceInvalid: {
		Title:    "Invalid tolerance",
		Template: "{label}: tolerance cannot be negative.",
	},
	codeGroupMultipleDefaults: {
		Title:    "Multiple defaults",
		Template: "{label}: select at most one default member.",
	},
	codeMemberAliasInvalid: {
		Title:    "Invalid alias",
		Template: "{label}: member alias must not contain commas or control characters.",
	},
	codeGroupRefRange: {
		Title:    "Missing target",
		Template: "{label}: references a removed or missing group.",
	},
	codeBadRef: {
		Title:    "Invalid target",
		Template: "{label}: contains an invalid target.",
	},

	// Rule errors.
	codeUnknownRuleType: {
		Title:    "Unknown type",
		Template: "{label}: unknown rule type.",
	},
	codeRuleValueRequired: {
		Title:    "Value required",
		Template: "{label}: value is required.",
	},
	codeRuleValueInvalid: {
		Title:    "Invalid value",
		Template: "{label}: value is invalid for this rule type.",
	},
	codeRulePayloadNotAllowed: {
		Title:    "Unexpected value",
		Template: "{label}: this rule type does not accept a value.",
	},
	codeNoResolveUnsupported: {
		Title:    "Unsupported option",
		Template: "{label}: no-resolve is not supported on this rule type.",
	},
	codeProviderRefRange: {
		Title:    "No provider",
		Template: "{label}: RULE-SET has no valid rule-provider selected.",
	},
	codeChildrenNotAllowed: {
		Title:    "Nested not allowed",
		Template: "{label}: nested rules are only allowed on logical rules (AND/OR/NOT).",
	},
	codeNotArity: {
		Title:    "Needs 1 rule",
		Template: "{label}: NOT must contain exactly 1 nested rule.",
	},
	codeLogicalArity: {
		Title:    "Needs 2+ rules",
		Template: "{label}: {ruleType} must contain at least 2 nested rules.",
	},
	codeMatchChild: {
		Title:    "Invalid nested",
		Template: "{label}: MATCH cannot be used as a nested rule.",
	},
	codeTargetRequired: {
		Title:    "Target required",
		Template: "{label}: target is required.",
	},
	codeChildTarget: {
		Title:    "Unexpected target",
		Template: "{label}: nested rules must not have a target.",
	},
	codeRuleDepthExceeded: {
		Title:    "Too deeply nested",
		Template: "{label}: logical rule nesting depth exceeds the limit (max {maxDepth}).",
	},

	// Provider errors.
	codeProviderNameEmpty: {
		Title:    "Name required",
		Template: "{label}: name is required.",
	},
	codeProviderNameInvalid: {
		Title:    "Invalid name",
		Template: "{label}: name contains forbidden characters.",
	},
	CodeProviderNameTaken: {
		Title:    "Duplicate",
		Template: `Duplicate rule-provider name "{name}".`,
	},
	codeProviderIntervalInvalid: {
		Title:    "Invalid interval",
		Template: "{label}: refresh interval must be at least 1 second.",
	},
	codeProviderMirrorInterval: {
		Title:    "Invalid interval",
		Template: "{label}: mirror interval cannot be negative.",
	},
	codeProviderAuthoredURLSet: {
		Title:    "Unexpected URL",
		Template: "{label}: authored rule-provider must not set a URL.",
	},
	codeProviderAuthoredNeedsRules: {
		Title:    "No rules",
		Template: "{label}: add at least one rule.",
	},
	codeProviderMatcherInvalid: {
		Title:    "Invalid rule",
		Template: "{label}, rule #{matcherNum}: {err}.",
	},
	codeProviderBadBehavior: {
		Title:    "Unknown behavior",
		Template: "{label}: unknown behavior.",
	},
	codeProviderBadFormat: {
		Title:    "Unknown format",
		Template: "{label}: unknown format.",
	},
	codeProviderURLEmpty: {
		Title:    "URL required",
		Template: "{label}: enter a source URL.",
	},
	codeProviderURLInvalid: {
		Title:    "Invalid URL",
		Template: "{label}: enter a valid http(s):// source URL without credentials.",
	},
	codeProviderBadSource: {
		Title:    "Unknown source",
		Template: "{label}: unknown provider source.",
	},

	// Base YAML errors.
	codeBaseYAMLTooLarge: {
		Title:    "Too large",
		Template: "Base YAML exceeds the 256 KB size limit.",
	},
	codeBaseYAMLInvalid: {
		Title:    "Invalid YAML",
		Template: "Base YAML syntax is invalid.",
	},
	CodeGeneratedKeyPresent: {
		Title:    "Reserved section",
		Template: "Base YAML must not define generated sections: {keys}.",
	},

	// Fallback error.
	CodeValidationError: {
		Title:    "Validation error",
		Template: "{label}: {err}.",
	},

	// Warning templates.
	CodeNoMatchRule: {
		Title:    "No MATCH rule",
		Template: "No MATCH rule — add a catch-all at the end.",
	},
	CodeLastRuleNotMatch: {
		Title:    "Not MATCH",
		Template: "Last rule is not MATCH — unmatched traffic will fall back to DIRECT.",
	},
	CodeUnreachableAfter: {
		Title:    "Unreachable below",
		Template: "Rule #{ruleNum} (MATCH): rules below it will be unreachable unless the target can return PASS.",
	},
	CodeUDPLeakPassGroup: {
		Title:    "UDP leak",
		Template: `Group "{group}" combines PASS with UDP-unsupported inbound(s) ({inbounds}): rules targeting it skip the generated UDP guard.`,
	},
	CodeUDPLeakPassRule: {
		Title:    "UDP leak",
		Template: `Rule #{ruleNum} ({ruleType} → "{target}"): UDP guard is skipped because the target can PASS — UDP on {inbounds} will fall through to {dest}.`,
	},

	// Info templates (hidden YAML synthesis).
	CodeInfoHiddenGlobal: {
		Title:    "Hidden GLOBAL",
		Template: "Renderer synthesizes a hidden select group named GLOBAL (hidden: true) in the generated YAML because no explicit GLOBAL group is defined.",
	},
	CodeInfoOrderedWrappersNamed: {
		Title:    "Hidden wrappers",
		Template: `Group "{group}" places inbound(s) ({inbounds}) before a static member: renderer wraps each inbound in a hidden named select group backed by /proxies/inbounds/<id> to preserve member order (renaming an inbound bumps the profile revision).`,
	},
	CodeInfoOrderedWrappersAnon: {
		Title:    "Hidden wrappers",
		Template: `Group "{group}" places inbound(s) ({inbounds}) before a static member: renderer wraps each inbound in a hidden _inbound_<id> select group backed by /proxies/inbounds/<id> to preserve member order.`,
	},
	CodeInfoStaticAliasWrappers: {
		Title:    "Alias wrapper",
		Template: `Group "{group}" aliases static member(s) ({aliases}): renderer synthesizes a hidden single-member select wrapper (hidden: true) for each aliased entry.`,
	},
	CodeInfoDirectInboundWrapper: {
		Title:    "Inbound wrapper",
		Template: `Direct inbound target "{inbound}" synthesizes a hidden _inbound_{inboundId} select wrapper backed by /proxies/inbounds/{inboundId}.`,
	},
	CodeInfoUDPGuardMatch: {
		Title:    "UDP guard",
		Template: "BlockUnsupportedUDP appends NETWORK,UDP,REJECT immediately after this MATCH rule.",
	},
	CodeInfoUDPGuardSubRule: {
		Title:    "UDP guard",
		Template: "BlockUnsupportedUDP appends SUB-RULE,(NETWORK,UDP),udp-guard-* and a hidden sub-rules section to preserve no-resolve on this {ruleType} rule.",
	},
	CodeInfoUDPGuardAND: {
		Title:    "UDP guard",
		Template: "BlockUnsupportedUDP appends AND,((NETWORK,UDP),({ruleType},...)),REJECT immediately after this rule.",
	},
}

// DiagnosticTitle returns the canonical short title for a diagnostic code (used by
// external callers such as service-layer DB diagnostics).
func DiagnosticTitle(code string) string {
	if tpl, ok := messageTemplates[code]; ok && tpl.Title != "" {
		return tpl.Title
	}

	return "Validation error"
}

// newDiagnostic builds a Diagnostic from messageTemplates[code], substituting named
// {key} placeholders with values from params via strings.NewReplacer.
func newDiagnostic(section DiagnosticSection, code string, params map[string]string) Diagnostic {
	tpl := messageTemplates[code]

	return Diagnostic{
		Section: section,
		Code:    code,
		Title:   tpl.Title,
		Message: renderTemplate(tpl.Template, params),
	}
}

func renderTemplate(tpl string, params map[string]string) string {
	if len(params) == 0 {
		return tpl
	}

	pairs := make([]string, 0, len(params)*2)
	for k, v := range params {
		pairs = append(pairs, "{"+k+"}", v)
	}

	return strings.NewReplacer(pairs...).Replace(tpl)
}

func runRegistry(checks []Check, d ConfigDraft, inbounds map[int64]InboundInfo) []Diagnostic {
	var out []Diagnostic

	for _, c := range checks {
		out = append(out, c.Run(d, inbounds)...)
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

func groupDisplayName(name string, idx int) string {
	trimmed := strings.TrimSpace(name)
	if trimmed != "" {
		return trimmed
	}

	return fmt.Sprintf("Group #%d", idx+1)
}

func refLabel(ref RefDraft, groups []GroupDraft) string {
	if ref.Kind == PolicyGroup && ref.GroupIdx != nil {
		idx := *ref.GroupIdx
		if idx >= 0 && idx < len(groups) {
			return groupDisplayName(groups[idx].Name, idx)
		}
	}

	return strings.ToUpper(string(ref.Kind))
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
