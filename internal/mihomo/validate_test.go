package mihomo

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/postlog/subgen/internal/utils"
)

func TestValidateBaseYAML(t *testing.T) {
	tt := []struct {
		name string
		base string
		err  error
	}{
		{name: "success.valid", base: "mode: rule\ndns: {}"},
		{name: "error.invalid_yaml", base: "foo: [unclosed", err: ErrBaseYAMLInvalid},
		{name: "error.generated_section", base: "rules: []", err: ErrGeneratedKeyPresent},
		{name: "error.sub_rules_reserved", base: "sub-rules: {}", err: ErrGeneratedKeyPresent},
	}

	t.Parallel()

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			require.ErrorIs(t, ValidateBaseYAML(tc.base), tc.err)
		})
	}
}

func TestValidateRoutingRules(t *testing.T) {
	tt := []struct {
		name         string
		rules        []RuleDraft
		numGroups    int
		numProviders int
		err          error
	}{
		{
			name: "success.valid",
			rules: []RuleDraft{
				{Type: RuleDomainSuffix, Value: utils.Ptr("x.com"), Target: &RefDraft{Kind: PolicyDirect}},
				{Type: RuleProcessPathRegex, Value: utils.Ptr(`^/Applications/.*\.app/`), Target: &RefDraft{Kind: PolicyDirect}},
				{Type: RuleRuleSet, ProviderIdx: utils.Ptr(0), Target: &RefDraft{Kind: PolicyDirect}},
				{Type: RuleMatch, Target: &RefDraft{Kind: PolicyGroup, GroupIdx: utils.Ptr(0)}},
			},
			numGroups:    1,
			numProviders: 1,
		},
		{
			name:  "error.bad_type",
			rules: []RuleDraft{{Type: "NOPE", Target: &RefDraft{Kind: PolicyDirect}}},
			err:   ErrUnknownRuleType,
		},
		{
			name:  "error.no_value",
			rules: []RuleDraft{{Type: RuleDomain, Target: &RefDraft{Kind: PolicyDirect}}},
			err:   ErrRuleValueRequired,
		},
		{
			name: "success.match_before_other_rules",
			rules: []RuleDraft{
				{Type: RuleMatch, Target: &RefDraft{Kind: PolicyPass}},
				{Type: RuleDomain, Value: utils.Ptr("x.com"), Target: &RefDraft{Kind: PolicyDirect}},
				{Type: RuleMatch, Target: &RefDraft{Kind: PolicyDirect}},
			},
		},
		{
			name:      "error.group_oob",
			rules:     []RuleDraft{{Type: RuleMatch, Target: &RefDraft{Kind: PolicyGroup, GroupIdx: utils.Ptr(3)}}},
			numGroups: 1,
			err:       ErrGroupRefRange,
		},
		{
			name:  "error.bad_ref",
			rules: []RuleDraft{{Type: RuleMatch, Target: &RefDraft{Kind: PolicyInbound}}}, // inbound without id
			err:   ErrBadRef,
		},
		{
			name:         "error.ruleset_provider_oob",
			rules:        []RuleDraft{{Type: RuleRuleSet, ProviderIdx: utils.Ptr(2), Target: &RefDraft{Kind: PolicyDirect}}},
			numProviders: 1,
			err:          ErrProviderRefRange,
		},
		{
			name:  "error.ruleset_no_provider",
			rules: []RuleDraft{{Type: RuleRuleSet, Target: &RefDraft{Kind: PolicyDirect}}}, // ProviderIdx nil
			err:   ErrProviderRefRange,
		},
		{
			name:  "error.value_on_match",
			rules: []RuleDraft{{Type: RuleMatch, Value: utils.Ptr("x"), Target: &RefDraft{Kind: PolicyDirect}}},
			err:   ErrRulePayloadNotAllowed,
		},
		{
			name:  "error.no_resolve_unsupported",
			rules: []RuleDraft{{Type: RuleDomain, Value: utils.Ptr("x.com"), NoResolve: utils.Ptr(true), Target: &RefDraft{Kind: PolicyDirect}}},
			err:   ErrNoResolveUnsupported,
		},
		{
			name: "success.logical_and",
			rules: []RuleDraft{
				{Type: RuleAnd, Target: &RefDraft{Kind: PolicyRejectDrop}, Children: []RuleDraft{
					{Type: RuleNetwork, Value: utils.Ptr("UDP")},
					{Type: RuleDstPort, Value: utils.Ptr("443")},
				}},
			},
		},
		{
			name: "success.logical_nested_with_ruleset_condition",
			rules: []RuleDraft{
				{Type: RuleOr, Target: &RefDraft{Kind: PolicyDirect}, Children: []RuleDraft{
					{Type: RuleNot, Children: []RuleDraft{{Type: RuleDomainSuffix, Value: utils.Ptr("ok.com")}}},
					{Type: RuleRuleSet, ProviderIdx: utils.Ptr(0)},
				}},
			},
			numProviders: 1,
		},
		{
			name: "error.and_too_few_conditions",
			rules: []RuleDraft{
				{Type: RuleAnd, Target: &RefDraft{Kind: PolicyDirect}, Children: []RuleDraft{{Type: RuleNetwork, Value: utils.Ptr("UDP")}}},
			},
			err: ErrLogicalArity,
		},
		{
			name: "error.not_arity",
			rules: []RuleDraft{
				{Type: RuleNot, Target: &RefDraft{Kind: PolicyDirect}, Children: []RuleDraft{
					{Type: RuleNetwork, Value: utils.Ptr("UDP")},
					{Type: RuleDstPort, Value: utils.Ptr("443")},
				}},
			},
			err: ErrNotArity,
		},
		{
			name: "error.match_in_condition",
			rules: []RuleDraft{
				{Type: RuleAnd, Target: &RefDraft{Kind: PolicyDirect}, Children: []RuleDraft{
					{Type: RuleMatch},
					{Type: RuleNetwork, Value: utils.Ptr("UDP")},
				}},
			},
			err: ErrMatchChild,
		},
		{
			name: "error.conditions_on_simple",
			rules: []RuleDraft{
				{Type: RuleDomain, Value: utils.Ptr("x.com"), Target: &RefDraft{Kind: PolicyDirect}, Children: []RuleDraft{
					{Type: RuleNetwork, Value: utils.Ptr("UDP")},
				}},
			},
			err: ErrChildrenNotAllowed,
		},
		{
			name: "error.logical_with_value",
			rules: []RuleDraft{
				{Type: RuleAnd, Value: utils.Ptr("x"), Target: &RefDraft{Kind: PolicyDirect}, Children: []RuleDraft{
					{Type: RuleNetwork, Value: utils.Ptr("UDP")},
					{Type: RuleDstPort, Value: utils.Ptr("443")},
				}},
			},
			err: ErrRulePayloadNotAllowed,
		},
		{
			name: "error.condition_provider_oob",
			rules: []RuleDraft{
				{Type: RuleAnd, Target: &RefDraft{Kind: PolicyDirect}, Children: []RuleDraft{
					{Type: RuleRuleSet, ProviderIdx: utils.Ptr(5)},
					{Type: RuleNetwork, Value: utils.Ptr("UDP")},
				}},
			},
			numProviders: 1,
			err:          ErrProviderRefRange,
		},
		{
			name: "error.unknown_condition_type",
			rules: []RuleDraft{
				{Type: RuleAnd, Target: &RefDraft{Kind: PolicyDirect}, Children: []RuleDraft{
					{Type: "NOPE"},
					{Type: RuleNetwork, Value: utils.Ptr("UDP")},
				}},
			},
			err: ErrUnknownRuleType,
		},
		{
			name: "error.condition_value_required",
			rules: []RuleDraft{
				{Type: RuleAnd, Target: &RefDraft{Kind: PolicyDirect}, Children: []RuleDraft{
					{Type: RuleDomain},
					{Type: RuleNetwork, Value: utils.Ptr("UDP")},
				}},
			},
			err: ErrRuleValueRequired,
		},
		{
			// A client may send noResolve:false unconditionally (no omitempty); an explicit
			// false on a logical rule is harmless and must NOT be rejected.
			name: "success.logical_explicit_false_no_resolve",
			rules: []RuleDraft{
				{Type: RuleAnd, NoResolve: utils.Ptr(false), Target: &RefDraft{Kind: PolicyDirect}, Children: []RuleDraft{
					{Type: RuleNetwork, Value: utils.Ptr("UDP")},
					{Type: RuleDstPort, Value: utils.Ptr("443")},
				}},
			},
		},
		{
			name: "success.child_rule_set_no_resolve",
			rules: []RuleDraft{
				{Type: RuleOr, Target: &RefDraft{Kind: PolicyDirect}, Children: []RuleDraft{
					{Type: RuleRuleSet, ProviderIdx: utils.Ptr(0)},
					{Type: RuleRuleSet, ProviderIdx: utils.Ptr(1), NoResolve: utils.Ptr(true)},
				}},
			},
			numProviders: 2,
		},
		{
			name: "error.unsupported_child_no_resolve",
			rules: []RuleDraft{
				{Type: RuleAnd, Target: &RefDraft{Kind: PolicyDirect}, Children: []RuleDraft{
					{Type: RuleNetwork, Value: utils.Ptr("UDP"), NoResolve: utils.Ptr(true)},
					{Type: RuleDstPort, Value: utils.Ptr("443")},
				}},
			},
			err: ErrNoResolveUnsupported,
		},
		{
			// A top-level rule must carry a target (a sub-rule's nil-target shape is invalid here).
			name:  "error.target_required",
			rules: []RuleDraft{{Type: RuleDomain, Value: utils.Ptr("x.com")}},
			err:   ErrTargetRequired,
		},
		{
			// A sub-rule must NOT carry a target — it is a matcher, not a routing decision.
			name: "error.child_has_target",
			rules: []RuleDraft{
				{Type: RuleAnd, Target: &RefDraft{Kind: PolicyDirect}, Children: []RuleDraft{
					{Type: RuleNetwork, Value: utils.Ptr("UDP"), Target: &RefDraft{Kind: PolicyDirect}},
					{Type: RuleDstPort, Value: utils.Ptr("443")},
				}},
			},
			err: ErrChildTarget,
		},
	}

	t.Parallel()

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			require.ErrorIs(t, ValidateRoutingRules(tc.rules, tc.numGroups, tc.numProviders), tc.err)
		})
	}
}

func TestValidateProxyGroups(t *testing.T) {
	tt := []struct {
		name   string
		groups []GroupDraft
		err    error
	}{
		{
			name: "success.valid",
			groups: []GroupDraft{
				{Name: "smart", Type: GroupSelect, Members: []RefDraft{{Kind: PolicyDirect}}},
				{Name: "Conn", Type: GroupSelect, Members: []RefDraft{{Kind: PolicyGroup, GroupIdx: utils.Ptr(0)}}},
			},
		},
		{
			name:   "error.no_name",
			groups: []GroupDraft{{Type: GroupSelect, Members: []RefDraft{{Kind: PolicyDirect}}}},
			err:    ErrGroupNameEmpty,
		},
		{
			name:   "error.name_dotdot",
			groups: []GroupDraft{{Name: "..", Type: GroupSelect, Members: []RefDraft{{Kind: PolicyDirect}}}},
			err:    ErrGroupNameInvalid,
		},
		{
			name:   "error.name_slash",
			groups: []GroupDraft{{Name: "RU/EU", Type: GroupSelect, Members: []RefDraft{{Kind: PolicyDirect}}}},
			err:    ErrGroupNameInvalid,
		},
		{
			name:   "error.name_comma",
			groups: []GroupDraft{{Name: "RU,EU", Type: GroupSelect, Members: []RefDraft{{Kind: PolicyDirect}}}},
			err:    ErrGroupNameInvalid,
		},
		{
			name:   "error.name_reserved_sentinel",
			groups: []GroupDraft{{Name: "__SUBGEN_EMPTY__", Type: GroupSelect, Members: []RefDraft{{Kind: PolicyDirect}}}},
			err:    ErrGroupNameInvalid,
		},
		{
			name:   "error.name_reserved_internal_prefix",
			groups: []GroupDraft{{Name: "__subgen_inbound_1__", Type: GroupSelect, Members: []RefDraft{{Kind: PolicyDirect}}}},
			err:    ErrGroupNameInvalid,
		},
		{
			name: "error.dup_name",
			groups: []GroupDraft{
				{Name: "g", Type: GroupSelect, Members: []RefDraft{{Kind: PolicyDirect}}},
				{Name: "g", Type: GroupSelect, Members: []RefDraft{{Kind: PolicyDirect}}},
			},
			err: ErrGroupNameTaken,
		},
		{
			name:   "error.bad_type",
			groups: []GroupDraft{{Name: "g", Type: "nope", Members: []RefDraft{{Kind: PolicyDirect}}}},
			err:    ErrGroupUnknownType,
		},
		{
			name:   "error.no_members",
			groups: []GroupDraft{{Name: "g", Type: GroupSelect}},
			err:    ErrGroupNoMembers,
		},
		{
			name: "error.cycle",
			groups: []GroupDraft{
				{Name: "a", Type: GroupSelect, Members: []RefDraft{{Kind: PolicyGroup, GroupIdx: utils.Ptr(1)}}},
				{Name: "b", Type: GroupSelect, Members: []RefDraft{{Kind: PolicyGroup, GroupIdx: utils.Ptr(0)}}},
			},
			err: ErrGroupCycle,
		},
		{
			name:   "error.field_on_select",
			groups: []GroupDraft{{Name: "g", Type: GroupSelect, Interval: utils.Ptr(300), Members: []RefDraft{{Kind: PolicyDirect}}}},
			err:    ErrGroupFieldNotAllowed,
		},
		{
			name:   "success.global_group_allowed",
			groups: []GroupDraft{{Name: "GLOBAL", Type: GroupSelect, Members: []RefDraft{{Kind: PolicyDirect}}}},
		},
		{
			name:   "error.name_reserved_builtin",
			groups: []GroupDraft{{Name: "DIRECT", Type: GroupSelect, Members: []RefDraft{{Kind: PolicyDirect}}}},
			err:    ErrGroupNameInvalid,
		},
		{
			name:   "error.health_check_url_invalid",
			groups: []GroupDraft{{Name: "fast", Type: GroupURLTest, URL: "ftp://bad", Members: []RefDraft{{Kind: PolicyDirect}}}},
			err:    ErrGroupURLInvalid,
		},
		{
			name:   "error.health_check_interval_zero",
			groups: []GroupDraft{{Name: "fast", Type: GroupURLTest, Interval: utils.Ptr(0), Members: []RefDraft{{Kind: PolicyDirect}}}},
			err:    ErrGroupIntervalInvalid,
		},
		{
			name:   "error.tolerance_negative",
			groups: []GroupDraft{{Name: "fast", Type: GroupURLTest, Tolerance: utils.Ptr(-1), Members: []RefDraft{{Kind: PolicyDirect}}}},
			err:    ErrGroupToleranceInvalid,
		},
		{
			name: "success.health_check_valid",
			groups: []GroupDraft{{
				Name: "fast", Type: GroupURLTest, URL: "https://cp.cloudflare.com/generate_204",
				Interval: utils.Ptr(300), Tolerance: utils.Ptr(0),
				Members: []RefDraft{{Kind: PolicyDirect}},
			}},
		},
		{
			name: "error.member_alias_comma",
			groups: []GroupDraft{{
				Name: "g", Type: GroupSelect,
				Members: []RefDraft{{Kind: PolicyDirect, Alias: "a,b"}},
			}},
			err: ErrMemberAliasInvalid,
		},
		{
			name: "error.member_alias_newline",
			groups: []GroupDraft{{
				Name: "g", Type: GroupSelect,
				Members: []RefDraft{{Kind: PolicyDirect, Alias: "a\nb"}},
			}},
			err: ErrMemberAliasInvalid,
		},
		{
			name: "success.explicit_default_on_select",
			groups: []GroupDraft{{
				Name: "g", Type: GroupSelect,
				Members: []RefDraft{{Kind: PolicyDirect}, {Kind: PolicyReject, Default: true}},
			}},
		},
		{
			name: "error.default_on_non_select",
			groups: []GroupDraft{{
				Name: "g", Type: GroupFallback,
				Members: []RefDraft{{Kind: PolicyDirect, Default: true}},
			}},
			err: ErrGroupFieldNotAllowed,
		},
		{
			name: "error.multiple_defaults",
			groups: []GroupDraft{{
				Name: "g", Type: GroupSelect,
				Members: []RefDraft{{Kind: PolicyDirect, Default: true}, {Kind: PolicyReject, Default: true}},
			}},
			err: ErrGroupMultipleDefaults,
		},
		{
			name: "success.ordered_select_inbound_before_direct_and_reject",
			groups: []GroupDraft{{
				Name: "Work", Type: GroupSelect,
				Members: []RefDraft{
					{Kind: PolicyInbound, InboundID: utils.Ptr(int64(1))},
					{Kind: PolicyDirect, Alias: "No VPN"},
					{Kind: PolicyReject},
				},
			}},
		},
		{
			name: "success.ordered_fallback_inbound_before_direct",
			groups: []GroupDraft{{
				Name: "Auto", Type: GroupFallback,
				Members: []RefDraft{
					{Kind: PolicyInbound, InboundID: utils.Ptr(int64(1))},
					{Kind: PolicyDirect},
				},
			}},
		},
		{
			name: "success.ordered_select_group_and_pass_before_inbound",
			groups: []GroupDraft{
				{Name: "Sub", Type: GroupURLTest, Members: []RefDraft{{Kind: PolicyInbound, InboundID: utils.Ptr(int64(2))}}},
				{
					Name: "Main", Type: GroupSelect,
					Members: []RefDraft{
						{Kind: PolicyGroup, GroupIdx: utils.Ptr(0)},
						{Kind: PolicyPass},
						{Kind: PolicyInbound, InboundID: utils.Ptr(int64(1))},
						{Kind: PolicyDirect},
					},
				},
			},
		},
		{
			name: "success.unordered_url_test_inbound_before_group",
			groups: []GroupDraft{
				{Name: "Sub", Type: GroupSelect, Members: []RefDraft{{Kind: PolicyDirect}}},
				{
					Name: "Fast", Type: GroupURLTest,
					Members: []RefDraft{
						{Kind: PolicyInbound, InboundID: utils.Ptr(int64(1))},
						{Kind: PolicyGroup, GroupIdx: utils.Ptr(0)},
					},
				},
			},
		},
		{
			name: "error.ordered_select_inbound_before_group",
			groups: []GroupDraft{
				{Name: "Sub", Type: GroupURLTest, Members: []RefDraft{{Kind: PolicyInbound, InboundID: utils.Ptr(int64(2))}}},
				{
					Name: "Main", Type: GroupSelect,
					Members: []RefDraft{
						{Kind: PolicyInbound, InboundID: utils.Ptr(int64(1))},
						{Kind: PolicyGroup, GroupIdx: utils.Ptr(0)},
					},
				},
			},
			err: ErrGroupInboundBeforeStatic,
		},
		{
			name: "error.ordered_fallback_inbound_before_group",
			groups: []GroupDraft{
				{Name: "Sub", Type: GroupURLTest, Members: []RefDraft{{Kind: PolicyInbound, InboundID: utils.Ptr(int64(2))}}},
				{
					Name: "Auto", Type: GroupFallback,
					Members: []RefDraft{
						{Kind: PolicyInbound, InboundID: utils.Ptr(int64(1))},
						{Kind: PolicyGroup, GroupIdx: utils.Ptr(0)},
					},
				},
			},
			err: ErrGroupInboundBeforeStatic,
		},
		{
			name: "error.ordered_select_inbound_before_pass",
			groups: []GroupDraft{{
				Name: "Toggle", Type: GroupSelect,
				Members: []RefDraft{
					{Kind: PolicyInbound, InboundID: utils.Ptr(int64(1))},
					{Kind: PolicyPass},
				},
			}},
			err: ErrGroupInboundBeforeStatic,
		},
		{
			name: "error.ordered_fallback_inbound_before_reject_drop",
			groups: []GroupDraft{{
				Name: "Safe", Type: GroupFallback,
				Members: []RefDraft{
					{Kind: PolicyInbound, InboundID: utils.Ptr(int64(1))},
					{Kind: PolicyRejectDrop},
				},
			}},
			err: ErrGroupInboundBeforeStatic,
		},
		{
			name: "error.ordered_relay_inbound_before_group",
			groups: []GroupDraft{
				{Name: "Exit", Type: GroupSelect, Members: []RefDraft{{Kind: PolicyDirect}}},
				{
					Name: "Chain", Type: GroupRelay,
					Members: []RefDraft{
						{Kind: PolicyInbound, InboundID: utils.Ptr(int64(1))},
						{Kind: PolicyGroup, GroupIdx: utils.Ptr(0)},
					},
				},
			},
			err: ErrGroupInboundBeforeStatic,
		},
	}

	t.Parallel()

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			require.ErrorIs(t, ValidateProxyGroups(tc.groups), tc.err)
		})
	}
}

func TestProxyGroup_SplitMembers(t *testing.T) {
	in1 := PolicyRef{Kind: PolicyInbound, InboundID: utils.Ptr(int64(1))}
	in2 := PolicyRef{Kind: PolicyInbound, InboundID: utils.Ptr(int64(2))}
	grp := PolicyRef{Kind: PolicyGroup, GroupID: utils.Ptr(int64(10))}
	dir := PolicyRef{Kind: PolicyDirect, Alias: "No VPN"}
	rej := PolicyRef{Kind: PolicyReject}
	pass := PolicyRef{Kind: PolicyPass}

	tt := []struct {
		name         string
		group        ProxyGroup
		wantStatic   []PolicyRef
		wantProvider []PolicyRef
	}{
		{
			name:       "static_only_group",
			group:      ProxyGroup{Type: GroupSelect, Members: []PolicyRef{grp, dir}},
			wantStatic: []PolicyRef{grp, dir},
		},
		{
			name:         "ordered_inbounds_and_direct_reject",
			group:        ProxyGroup{Type: GroupSelect, Members: []PolicyRef{in1, dir, rej}},
			wantProvider: []PolicyRef{in1, dir, rej},
		},
		{
			name:         "ordered_group_before_inbound_and_direct",
			group:        ProxyGroup{Type: GroupFallback, Members: []PolicyRef{dir, grp, in1, rej}},
			wantStatic:   []PolicyRef{dir, grp},
			wantProvider: []PolicyRef{in1, rej},
		},
		{
			name:         "ordered_pass_before_inbound",
			group:        ProxyGroup{Type: GroupSelect, Members: []PolicyRef{pass, in1, dir}},
			wantStatic:   []PolicyRef{pass},
			wantProvider: []PolicyRef{in1, dir},
		},
		{
			name:         "unordered_url_test_keeps_direct_static",
			group:        ProxyGroup{Type: GroupURLTest, Members: []PolicyRef{in1, dir, in2}},
			wantStatic:   []PolicyRef{dir},
			wantProvider: []PolicyRef{in1, in2},
		},
		{
			name:         "legacy_invalid_order_still_routes_inbound_to_provider",
			group:        ProxyGroup{Type: GroupFallback, Members: []PolicyRef{in1, grp}},
			wantStatic:   []PolicyRef{grp},
			wantProvider: []PolicyRef{in1},
		},
	}

	t.Parallel()

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			gotStatic, gotProvider := tc.group.SplitMembers()
			assert.Equal(t, tc.wantStatic, gotStatic)
			assert.Equal(t, tc.wantProvider, gotProvider)
		})
	}
}

func TestValidateRuleProviders(t *testing.T) {
	tt := []struct {
		name  string
		provs []RuleProvider
		err   error
	}{
		{
			name:  "success.valid",
			provs: []RuleProvider{{Name: "geosite", Behavior: "domain", Format: "mrs", URL: "https://x/geosite.mrs", Interval: 3600}},
		},
		{
			name:  "error.empty_name",
			provs: []RuleProvider{{Behavior: "domain", Format: "mrs", URL: "https://x", Interval: 3600}},
			err:   ErrProviderNameEmpty,
		},
		{
			name:  "error.bad_behavior",
			provs: []RuleProvider{{Name: "p", Behavior: "nope", Format: "mrs", URL: "https://x", Interval: 3600}},
			err:   ErrProviderBadBehavior,
		},
		{
			name:  "error.bad_format",
			provs: []RuleProvider{{Name: "p", Behavior: "domain", Format: "nope", URL: "https://x", Interval: 3600}},
			err:   ErrProviderBadFormat,
		},
		{
			name:  "error.empty_url",
			provs: []RuleProvider{{Name: "p", Behavior: "domain", Format: "mrs", Interval: 3600}},
			err:   ErrProviderURLEmpty,
		},
		{
			name:  "error.interval_zero",
			provs: []RuleProvider{{Name: "p", Behavior: "domain", Format: "mrs", URL: "https://x", Interval: 0}},
			err:   ErrProviderIntervalInvalid,
		},
		{
			name:  "error.interval_negative",
			provs: []RuleProvider{{Name: "p", Behavior: "domain", Format: "mrs", URL: "https://x", Interval: -10}},
			err:   ErrProviderIntervalInvalid,
		},
		{
			name:  "error.mirror_interval_negative",
			provs: []RuleProvider{{Name: "p", Behavior: "domain", Format: "mrs", URL: "https://x", Interval: 3600, Mirror: true, MirrorInterval: -1}},
			err:   ErrProviderMirrorIntervalInvalid,
		},
		{
			name: "success.authored",
			provs: []RuleProvider{{
				Name: "own", Source: RuleProviderAuthored, Behavior: "classical", Format: "text", Interval: 3600,
				Matchers: []RoutingRule{
					{Type: RuleDomainKeyword, Value: utils.Ptr("ads")},
					{Type: RuleIPCIDR, Value: utils.Ptr("10.0.0.0/8"), NoResolve: utils.Ptr(true)},
					{Type: RuleAnd, Children: []RoutingRule{
						{Type: RuleNetwork, Value: utils.Ptr("udp")},
						{Type: RuleDstPort, Value: utils.Ptr("53")},
					}},
				},
			}},
		},
		{
			name: "error.authored_url_set",
			provs: []RuleProvider{{
				Name: "own", Source: RuleProviderAuthored, URL: "https://x", Interval: 3600,
				Matchers: []RoutingRule{{Type: RuleDomain, Value: utils.Ptr("a.com")}},
			}},
			err: ErrProviderAuthoredURLSet,
		},
		{
			name:  "error.authored_no_matchers",
			provs: []RuleProvider{{Name: "own", Source: RuleProviderAuthored, Interval: 3600}},
			err:   ErrProviderAuthoredNeedsMatchers,
		},
		{
			name: "error.authored_matcher_match",
			provs: []RuleProvider{{
				Name: "own", Source: RuleProviderAuthored, Interval: 3600,
				Matchers: []RoutingRule{{Type: RuleMatch}},
			}},
			err: ErrProviderMatcherUnsupported,
		},
		{
			name: "error.authored_matcher_ruleset",
			provs: []RuleProvider{{
				Name: "own", Source: RuleProviderAuthored, Interval: 3600,
				Matchers: []RoutingRule{{Type: RuleRuleSet}},
			}},
			err: ErrProviderMatcherUnsupported,
		},
		{
			name: "error.authored_matcher_target",
			provs: []RuleProvider{{
				Name: "own", Source: RuleProviderAuthored, Interval: 3600,
				Matchers: []RoutingRule{{Type: RuleDomain, Value: utils.Ptr("a.com"), Target: &PolicyRef{Kind: PolicyDirect}}},
			}},
			err: ErrChildTarget,
		},
		{
			name: "error.authored_no_resolve_unsupported",
			provs: []RuleProvider{{
				Name: "own", Source: RuleProviderAuthored, Interval: 3600,
				Matchers: []RoutingRule{{Type: RuleDomain, Value: utils.Ptr("a.com"), NoResolve: utils.Ptr(true)}},
			}},
			err: ErrNoResolveUnsupported,
		},
		{
			name: "success.authored_child_no_resolve",
			provs: []RuleProvider{{
				Name: "own", Source: RuleProviderAuthored, Interval: 3600,
				Matchers: []RoutingRule{{Type: RuleNot, Children: []RoutingRule{
					{Type: RuleIPCIDR, Value: utils.Ptr("10.0.0.0/8"), NoResolve: utils.Ptr(true)},
				}}},
			}},
		},
		{
			name:  "error.bad_source",
			provs: []RuleProvider{{Name: "p", Source: "weird", Behavior: "domain", Format: "mrs", URL: "https://x", Interval: 3600}},
			err:   ErrProviderBadSource,
		},
		{
			name:  "error.name_dot",
			provs: []RuleProvider{{Name: ".", Source: RuleProviderAuthored, Interval: 3600, Matchers: []RoutingRule{{Type: RuleDomain, Value: utils.Ptr("a.com")}}}},
			err:   ErrProviderNameInvalid,
		},
		{
			name:  "error.name_dotdot",
			provs: []RuleProvider{{Name: "..", Source: RuleProviderAuthored, Interval: 3600, Matchers: []RoutingRule{{Type: RuleDomain, Value: utils.Ptr("a.com")}}}},
			err:   ErrProviderNameInvalid,
		},
		{
			name:  "error.name_slash",
			provs: []RuleProvider{{Name: "a/b", Source: RuleProviderAuthored, Interval: 3600, Matchers: []RoutingRule{{Type: RuleDomain, Value: utils.Ptr("a.com")}}}},
			err:   ErrProviderNameInvalid,
		},
		{
			name:  "error.name_comma",
			provs: []RuleProvider{{Name: "a,b", Source: RuleProviderExternal, Behavior: "domain", Format: "mrs", URL: "https://x", Interval: 3600}},
			err:   ErrProviderNameInvalid,
		},
		{
			name:  "error.name_newline",
			provs: []RuleProvider{{Name: "a\nb", Source: RuleProviderAuthored, Interval: 3600, Matchers: []RoutingRule{{Type: RuleDomain, Value: utils.Ptr("a.com")}}}},
			err:   ErrProviderNameInvalid,
		},
		{
			name: "error.authored_matcher_value_newline",
			provs: []RuleProvider{{
				Name: "own", Source: RuleProviderAuthored, Interval: 3600,
				Matchers: []RoutingRule{{Type: RuleDomain, Value: utils.Ptr("a.com\nDOMAIN,evil.com")}},
			}},
			err: ErrRuleValueInvalid,
		},
	}

	t.Parallel()

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			require.ErrorIs(t, ValidateRuleProviders(tc.provs), tc.err)
		})
	}
}

func TestValidateProfile(t *testing.T) {
	tt := []struct {
		name    string
		profile Profile
		err     error
	}{
		{
			name:    "success.valid",
			profile: Profile{Title: "Freedom", Filename: "freedom.yaml", UpdateInterval: 1, ProxiesInterval: 3600},
		},
		{
			name:    "error.title_empty",
			profile: Profile{Title: "", Filename: "freedom.yaml", UpdateInterval: 1, ProxiesInterval: 3600},
			err:     ErrProfileTitleEmpty,
		},
		{
			name:    "error.title_control_char",
			profile: Profile{Title: "Free\ndom", Filename: "freedom.yaml", UpdateInterval: 1, ProxiesInterval: 3600},
			err:     ErrProfileTitleInvalid,
		},
		{
			name:    "error.filename_empty",
			profile: Profile{Title: "Freedom", Filename: "", UpdateInterval: 1, ProxiesInterval: 3600},
			err:     ErrProfileFilenameEmpty,
		},
		{
			name:    "error.filename_path_separator",
			profile: Profile{Title: "Freedom", Filename: "sub/dir.yaml", UpdateInterval: 1, ProxiesInterval: 3600},
			err:     ErrProfileFilenameInvalid,
		},
		{
			name:    "error.filename_control_char",
			profile: Profile{Title: "Freedom", Filename: "a\nb.yaml", UpdateInterval: 1, ProxiesInterval: 3600},
			err:     ErrProfileFilenameInvalid,
		},
		{
			name:    "error.interval_zero",
			profile: Profile{Title: "Freedom", Filename: "freedom.yaml", UpdateInterval: 0, ProxiesInterval: 3600},
			err:     ErrProfileUpdateIntervalInvalid,
		},
		{
			name:    "error.interval_negative",
			profile: Profile{Title: "Freedom", Filename: "freedom.yaml", UpdateInterval: -3, ProxiesInterval: 3600},
			err:     ErrProfileUpdateIntervalInvalid,
		},
		{
			name:    "error.proxies_interval_zero",
			profile: Profile{Title: "Freedom", Filename: "freedom.yaml", UpdateInterval: 1, ProxiesInterval: 0},
			err:     ErrProfileProxiesIntervalInvalid,
		},
		{
			name:    "error.proxies_interval_negative",
			profile: Profile{Title: "Freedom", Filename: "freedom.yaml", UpdateInterval: 1, ProxiesInterval: -10},
			err:     ErrProfileProxiesIntervalInvalid,
		},
	}

	t.Parallel()

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			require.ErrorIs(t, ValidateProfile(tc.profile), tc.err)
		})
	}
}

func TestValidateRuleValue(t *testing.T) {
	t.Parallel()

	tt := []struct {
		name string
		typ  RuleType
		val  string
		err  error
	}{
		{name: "success.ip_cidr_v4", typ: RuleIPCIDR, val: "10.0.0.0/8"},
		{name: "success.ip_cidr_v6", typ: RuleIPCIDR, val: "2001:db8::/32"},
		{name: "error.ip_cidr_bad", typ: RuleIPCIDR, val: "not-a-cidr", err: ErrRuleValueInvalid},
		{name: "success.ip_cidr6", typ: RuleIPCIDR6, val: "fe80::/10"},
		{name: "error.ip_cidr6_given_v4", typ: RuleIPCIDR6, val: "10.0.0.0/8", err: ErrRuleValueInvalid},
		{name: "success.port_single", typ: RuleDstPort, val: "443"},
		{name: "success.port_range", typ: RuleDstPort, val: "8000-8080"},
		{name: "success.port_slash_list", typ: RuleSrcPort, val: "80/443/8000-8080"},
		{name: "error.port_zero", typ: RuleDstPort, val: "0", err: ErrRuleValueInvalid},
		{name: "error.port_overflow", typ: RuleDstPort, val: "70000", err: ErrRuleValueInvalid},
		{name: "error.port_reversed_range", typ: RuleDstPort, val: "8080-8000", err: ErrRuleValueInvalid},
		{name: "error.port_comma", typ: RuleDstPort, val: "80,443", err: ErrRuleValueInvalid},
		{name: "success.network_tcp", typ: RuleNetwork, val: "tcp"},
		{name: "success.network_UDP", typ: RuleNetwork, val: "UDP"},
		{name: "error.network_bad", typ: RuleNetwork, val: "icmp", err: ErrRuleValueInvalid},
		{name: "success.asn", typ: RuleIPASN, val: "13335"},
		{name: "error.asn_bad", typ: RuleIPASN, val: "AS13335", err: ErrRuleValueInvalid},
		{name: "success.dscp_max", typ: RuleDSCP, val: "63"},
		{name: "error.dscp_overflow", typ: RuleDSCP, val: "64", err: ErrRuleValueInvalid},
		{name: "success.regex_with_quantifier_comma", typ: RuleDomainRegex, val: `^a{1,3}\.example\.com$`},
		{name: "error.regex_unclosed", typ: RuleDomainRegex, val: `[unclosed`, err: ErrRuleValueInvalid},
		{name: "error.domain_comma", typ: RuleDomainSuffix, val: "a.com,b.com", err: ErrRuleValueInvalid},
		{name: "error.domain_newline", typ: RuleDomainSuffix, val: "a.com\nb.com", err: ErrRuleValueInvalid},
	}

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			target := RefDraft{Kind: PolicyDirect}
			err := ValidateRoutingRules([]RuleDraft{{Type: tc.typ, Value: &tc.val, Target: &target}}, 0, 0)
			require.ErrorIs(t, err, tc.err)
		})
	}
}

func TestValidateDraft_AllowsPassGroupWithUDPGuardsAndMultipleMatch(t *testing.T) {
	t.Parallel()

	first, nested := 0, 1
	d := ConfigDraft{
		Profile: Profile{
			Title:               "Demo",
			Filename:            "demo.yaml",
			UpdateInterval:      24,
			ProxiesInterval:     1800,
			BlockUnsupportedUDP: true,
		},
		Groups: []GroupDraft{
			{Name: "Toggle", Type: GroupSelect, Members: []RefDraft{{Kind: PolicyGroup, GroupIdx: &nested}, {Kind: PolicyDirect}}},
			{Name: "PassHelper", Type: GroupSelect, Members: []RefDraft{{Kind: PolicyPass}}},
		},
		Rules: []RuleDraft{
			{Type: RuleMatch, Target: &RefDraft{Kind: PolicyGroup, GroupIdx: &first}},
			{Type: RuleDomainSuffix, Value: utils.Ptr("example.com"), Target: &RefDraft{Kind: PolicyDirect}},
			{Type: RuleMatch, Target: &RefDraft{Kind: PolicyDirect}},
		},
	}

	require.NoError(t, ValidateDraft(d))
}
