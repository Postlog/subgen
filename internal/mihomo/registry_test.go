package mihomo

import (
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func intPtr(v int) *int       { return &v }
func int64Ptr(v int64) *int64 { return &v }
func strPtr(v string) *string { return &v }
func boolPtr(v bool) *bool    { return &v }

var unresolvedTokenRe = regexp.MustCompile(`\{[a-zA-Z0-9_]+\}`)

func assertValidDiagnostics(t *testing.T, diags []Diagnostic) {
	t.Helper()

	for _, d := range diags {
		tpl, ok := messageTemplates[d.Code]
		assert.True(t, ok, "code %q missing from messageTemplates", d.Code)
		assert.NotEmpty(t, d.Title, "empty Title for code %q", d.Code)
		assert.Equal(t, tpl.Title, d.Title, "Title mismatch for code %q", d.Code)
		assert.NotEmpty(t, d.Message, "empty Message for code %q", d.Code)
		assert.False(t, unresolvedTokenRe.MatchString(d.Title), "unresolved token in Title %q (code %q)", d.Title, d.Code)
		assert.False(t, unresolvedTokenRe.MatchString(d.Message), "unresolved token in Message %q (code %q)", d.Message, d.Code)
	}
}

func TestAnalyzeWarnings(t *testing.T) {
	t.Parallel()

	inbounds := map[int64]InboundInfo{
		1: {ID: 1, Name: "Work hy2", UDP: true, Available: true},
		2: {ID: 2, Name: "Work tcp-only", UDP: false, Available: true},
		3: {ID: 3, Name: "NL hy2", UDP: true, Available: true},
		4: {ID: 4, Name: "Unassigned tcp", UDP: false, Available: false},
	}

	t.Run("no_match_rule", func(t *testing.T) {
		t.Parallel()

		draft := ConfigDraft{
			Rules: []RuleDraft{{Type: RuleDomainSuffix, Value: strPtr("example.com"), Target: &RefDraft{Kind: PolicyDirect}}},
		}
		got := AnalyzeWarnings(draft, inbounds)
		require.Len(t, got, 1)
		assertValidDiagnostics(t, got)
		assert.Equal(t, SectionRules, got[0].Section)
		assert.Equal(t, CodeNoMatchRule, got[0].Code)
		assert.Equal(t, "No MATCH rule", got[0].Title)
	})

	t.Run("last_rule_not_match_and_unreachable_after_match", func(t *testing.T) {
		t.Parallel()

		draft := ConfigDraft{
			Groups: []GroupDraft{
				{Name: "DirectOnly", Type: GroupSelect, Members: []RefDraft{{Kind: PolicyDirect}}},
			},
			Rules: []RuleDraft{
				{Type: RuleMatch, Target: &RefDraft{Kind: PolicyGroup, GroupIdx: intPtr(0)}},
				{Type: RuleDomainSuffix, Value: strPtr("example.com"), Target: &RefDraft{Kind: PolicyDirect}},
			},
		}
		got := AnalyzeWarnings(draft, inbounds)
		require.Len(t, got, 2)
		assertValidDiagnostics(t, got)
		assert.Equal(t, CodeLastRuleNotMatch, got[0].Code)
		assert.Equal(t, CodeUnreachableAfter, got[1].Code)
		require.NotNil(t, got[1].RuleIdx)
		assert.Equal(t, 0, *got[1].RuleIdx)
		assert.Equal(t, "DirectOnly", got[1].TargetName)
	})

	t.Run("pass_with_udp_false_reports_group_branch_and_rule", func(t *testing.T) {
		t.Parallel()

		draft := ConfigDraft{
			Profile: Profile{BlockUnsupportedUDP: true},
			Groups: []GroupDraft{
				{
					Name: "Work Mode",
					Type: GroupSelect,
					Members: []RefDraft{
						{Kind: PolicyPass},
						{Kind: PolicyGroup, GroupIdx: intPtr(1)},
					},
				},
				{
					Name: "Work Proto",
					Type: GroupSelect,
					Members: []RefDraft{
						{Kind: PolicyInbound, InboundID: int64Ptr(1)},
						{Kind: PolicyInbound, InboundID: int64Ptr(2)},
						{Kind: PolicyInbound, InboundID: int64Ptr(4)}, // unavailable -> ignored
					},
				},
				{
					Name: "Google Toggle",
					Type: GroupSelect,
					Members: []RefDraft{
						{Kind: PolicyPass},
						{Kind: PolicyInbound, InboundID: int64Ptr(3)}, // udp=true -> clean!
					},
				},
			},
			Rules: []RuleDraft{
				{Type: RuleDomainSuffix, Value: strPtr("google.com"), Target: &RefDraft{Kind: PolicyGroup, GroupIdx: intPtr(2)}},
				{Type: RuleMatch, Target: &RefDraft{Kind: PolicyGroup, GroupIdx: intPtr(0)}},
				{Type: RuleMatch, Target: &RefDraft{Kind: PolicyDirect}},
			},
		}

		got := AnalyzeWarnings(draft, inbounds)
		require.Len(t, got, 2)
		assertValidDiagnostics(t, got)

		// Group warning on Work Mode (idx 0), leaking member idx 1 (Work Proto), inbound "Work tcp-only" only.
		assert.Equal(t, SectionGroups, got[0].Section)
		assert.Equal(t, CodeUDPLeakPassGroup, got[0].Code)
		require.NotNil(t, got[0].GroupIdx)
		assert.Equal(t, 0, *got[0].GroupIdx)
		assert.Equal(t, []int{1}, got[0].MemberIndices)
		assert.Equal(t, []string{"Work tcp-only"}, got[0].Inbounds)

		// Rule warning on rule idx 1 (upper MATCH -> Work Mode), falls through to later rules (not DIRECT).
		assert.Equal(t, SectionRules, got[1].Section)
		assert.Equal(t, CodeUDPLeakPassRule, got[1].Code)
		require.NotNil(t, got[1].RuleIdx)
		assert.Equal(t, 1, *got[1].RuleIdx)
		assert.Equal(t, "MATCH", got[1].RuleType)
		assert.Equal(t, "Work Mode", got[1].TargetName)
		assert.Equal(t, []string{"Work tcp-only"}, got[1].Inbounds)
		assert.False(t, got[1].FallsToDirect)
	})

	t.Run("block_unsupported_udp_disabled_emits_no_leak_warnings", func(t *testing.T) {
		t.Parallel()

		draft := ConfigDraft{
			Profile: Profile{BlockUnsupportedUDP: false},
			Groups: []GroupDraft{
				{Name: "Work", Type: GroupSelect, Members: []RefDraft{{Kind: PolicyPass}, {Kind: PolicyInbound, InboundID: int64Ptr(2)}}},
			},
			Rules: []RuleDraft{
				{Type: RuleMatch, Target: &RefDraft{Kind: PolicyGroup, GroupIdx: intPtr(0)}},
			},
		}
		got := AnalyzeWarnings(draft, inbounds)
		assert.Empty(t, got)
	})

	t.Run("cyclic_groups_do_not_loop", func(t *testing.T) {
		t.Parallel()

		draft := ConfigDraft{
			Profile: Profile{BlockUnsupportedUDP: true},
			Groups: []GroupDraft{
				{Name: "A", Type: GroupSelect, Members: []RefDraft{{Kind: PolicyPass}, {Kind: PolicyGroup, GroupIdx: intPtr(1)}}},
				{Name: "B", Type: GroupSelect, Members: []RefDraft{{Kind: PolicyGroup, GroupIdx: intPtr(0)}, {Kind: PolicyInbound, InboundID: int64Ptr(2)}}},
			},
			Rules: []RuleDraft{
				{Type: RuleMatch, Target: &RefDraft{Kind: PolicyGroup, GroupIdx: intPtr(0)}},
			},
		}
		got := AnalyzeWarnings(draft, inbounds)
		assert.NotEmpty(t, got)
		assertValidDiagnostics(t, got)
	})
}

func TestCollectErrors_MultipleSections(t *testing.T) {
	t.Parallel()

	draft := ConfigDraft{
		InboundAliases: map[int64]string{
			0: "zero",
			1: "bad,alias",
		},
		Profile: Profile{
			Title:           "",
			Filename:        "bad/name",
			UpdateInterval:  0,
			ProxiesInterval: 0,
		},
		Groups: []GroupDraft{
			{Name: "", Type: GroupSelect, Members: nil},
		},
		Rules: []RuleDraft{
			{Type: RuleDomainSuffix, Target: &RefDraft{Kind: PolicyDirect}},
		},
		Providers: []RuleProvider{
			{Name: "p1", Source: RuleProviderAuthored, Interval: 60},
		},
		BaseYAML: "rules:\n  - MATCH,DIRECT\n",
	}

	got := CollectErrors(draft)
	assertValidDiagnostics(t, got)

	sections := map[DiagnosticSection]int{}
	for _, d := range got {
		sections[d.Section]++
	}

	assert.Equal(t, 2, sections[SectionAliases])
	assert.GreaterOrEqual(t, sections[SectionProfile], 4)
	assert.GreaterOrEqual(t, sections[SectionGroups], 1)
	assert.GreaterOrEqual(t, sections[SectionRules], 1)
	assert.GreaterOrEqual(t, sections[SectionProviders], 1)
	assert.Equal(t, 1, sections[SectionBaseYAML])
}

func TestAnalyzeInfos(t *testing.T) {
	t.Parallel()

	inbounds := map[int64]InboundInfo{
		1: {ID: 1, Name: "NL VLESS", UDP: true, Available: true},
		2: {ID: 2, Name: "DE Hy2", UDP: true, Available: true},
		3: {ID: 3, Name: "Unavailable", UDP: true, Available: false},
	}

	t.Run("profile_hide_global", func(t *testing.T) {
		t.Parallel()

		got := AnalyzeInfos(ConfigDraft{
			Profile: Profile{HideGlobal: true},
			Groups:  []GroupDraft{{Name: "Proxy", Type: GroupSelect, Members: []RefDraft{{Kind: PolicyDirect}}}},
		}, inbounds)
		require.Len(t, got, 1)
		assertValidDiagnostics(t, got)
		assert.Equal(t, SectionProfile, got[0].Section)
		assert.Equal(t, CodeInfoHiddenGlobal, got[0].Code)
		assert.Equal(t, "Hidden GLOBAL", got[0].Title)
	})

	t.Run("profile_hide_global_negative_explicit_global", func(t *testing.T) {
		t.Parallel()

		got := AnalyzeInfos(ConfigDraft{
			Profile: Profile{HideGlobal: true},
			Groups:  []GroupDraft{{Name: "GLOBAL", Type: GroupSelect, Members: []RefDraft{{Kind: PolicyDirect}}}},
		}, inbounds)
		assert.Empty(t, got)
	})

	t.Run("profile_hide_global_negative_disabled", func(t *testing.T) {
		t.Parallel()

		got := AnalyzeInfos(ConfigDraft{
			Profile: Profile{HideGlobal: false},
		}, inbounds)
		assert.Empty(t, got)
	})

	t.Run("group_ordered_wrappers_named_and_anon", func(t *testing.T) {
		t.Parallel()

		draft := ConfigDraft{
			Groups: []GroupDraft{
				{
					Name: "Main",
					Type: GroupSelect,
					Members: []RefDraft{
						{Kind: PolicyInbound, InboundID: int64Ptr(1), Alias: "Fast NL"},
						{Kind: PolicyInbound, InboundID: int64Ptr(3)}, // unavailable -> omitted
						{Kind: PolicyDirect},
					},
				},
				{
					Name: "Auto",
					Type: GroupFallback,
					Members: []RefDraft{
						{Kind: PolicyInbound, InboundID: int64Ptr(2)},
						{Kind: PolicyDirect},
					},
				},
				{
					Name: "Chain",
					Type: GroupRelay,
					Members: []RefDraft{
						{Kind: PolicyInbound, InboundID: int64Ptr(1)},
						{Kind: PolicyGroup, GroupIdx: intPtr(1)},
					},
				},
			},
		}

		got := AnalyzeInfos(draft, inbounds)
		require.Len(t, got, 3)
		assertValidDiagnostics(t, got)

		assert.Equal(t, SectionGroups, got[0].Section)
		assert.Equal(t, CodeInfoOrderedWrappersNamed, got[0].Code)
		assert.Equal(t, "Hidden wrappers", got[0].Title)
		require.NotNil(t, got[0].GroupIdx)
		assert.Equal(t, 0, *got[0].GroupIdx)
		assert.Equal(t, []string{"Fast NL"}, got[0].Inbounds)

		assert.Equal(t, CodeInfoOrderedWrappersAnon, got[1].Code)
		require.NotNil(t, got[1].GroupIdx)
		assert.Equal(t, 1, *got[1].GroupIdx)
		assert.Equal(t, []string{"DE Hy2"}, got[1].Inbounds)

		assert.Equal(t, CodeInfoOrderedWrappersAnon, got[2].Code)
		require.NotNil(t, got[2].GroupIdx)
		assert.Equal(t, 2, *got[2].GroupIdx)
		assert.Equal(t, []string{"NL VLESS"}, got[2].Inbounds)
	})

	t.Run("group_ordered_wrappers_negative_static_before_inbound_and_unordered_types", func(t *testing.T) {
		t.Parallel()

		draft := ConfigDraft{
			Groups: []GroupDraft{
				{
					Name: "StaticFirst",
					Type: GroupSelect,
					Members: []RefDraft{
						{Kind: PolicyDirect},
						{Kind: PolicyInbound, InboundID: int64Ptr(1)},
					},
				},
				{
					Name: "URLTestMixed",
					Type: GroupURLTest,
					Members: []RefDraft{
						{Kind: PolicyInbound, InboundID: int64Ptr(1)},
						{Kind: PolicyDirect},
					},
				},
				{
					Name: "LBMixed",
					Type: GroupLoadBalance,
					Members: []RefDraft{
						{Kind: PolicyInbound, InboundID: int64Ptr(1)},
						{Kind: PolicyDirect},
					},
				},
				{
					Name: "OnlyUnavailable",
					Type: GroupSelect,
					Members: []RefDraft{
						{Kind: PolicyInbound, InboundID: int64Ptr(3)},
						{Kind: PolicyDirect},
					},
				},
			},
		}

		got := AnalyzeInfos(draft, inbounds)
		assert.Empty(t, got)
	})

	t.Run("group_static_aliases", func(t *testing.T) {
		t.Parallel()

		draft := ConfigDraft{
			Groups: []GroupDraft{
				{
					Name: "Mode",
					Type: GroupSelect,
					Members: []RefDraft{
						{Kind: PolicyDirect, Alias: "Direct Route"},
						{Kind: PolicyReject, Alias: "Block"},
						{Kind: PolicyInbound, InboundID: int64Ptr(1), Alias: "Inbound Alias Ignored"},
					},
				},
				{
					Name: "InboundOnlyAlias",
					Type: GroupSelect,
					Members: []RefDraft{
						{Kind: PolicyInbound, InboundID: int64Ptr(1), Alias: "Only Inbound"},
					},
				},
			},
		}

		got := AnalyzeInfos(draft, inbounds)
		require.Len(t, got, 1)
		assertValidDiagnostics(t, got)
		assert.Equal(t, SectionGroups, got[0].Section)
		assert.Equal(t, CodeInfoStaticAliasWrappers, got[0].Code)
		assert.Equal(t, "Alias wrapper", got[0].Title)
		require.NotNil(t, got[0].GroupIdx)
		assert.Equal(t, 0, *got[0].GroupIdx)
		assert.Equal(t, []int{0, 1}, got[0].MemberIndices)
		assert.Contains(t, got[0].Message, "Direct Route, Block")
	})

	t.Run("rule_direct_inbound", func(t *testing.T) {
		t.Parallel()

		draft := ConfigDraft{
			Rules: []RuleDraft{
				{Type: RuleDomainSuffix, Value: strPtr("example.com"), Target: &RefDraft{Kind: PolicyInbound, InboundID: int64Ptr(1)}},
				{Type: RuleDomainSuffix, Value: strPtr("hidden.com"), Target: &RefDraft{Kind: PolicyInbound, InboundID: int64Ptr(3)}}, // unavailable
				{Type: RuleMatch, Target: &RefDraft{Kind: PolicyDirect}},
			},
		}

		got := AnalyzeInfos(draft, inbounds)
		require.Len(t, got, 1)
		assertValidDiagnostics(t, got)
		assert.Equal(t, SectionRules, got[0].Section)
		assert.Equal(t, CodeInfoDirectInboundWrapper, got[0].Code)
		assert.Equal(t, "Inbound wrapper", got[0].Title)
		require.NotNil(t, got[0].RuleIdx)
		assert.Equal(t, 0, *got[0].RuleIdx)
		assert.Equal(t, "NL VLESS", got[0].TargetName)
		assert.Contains(t, got[0].Message, "_inbound_1")
		assert.Contains(t, got[0].Message, "/proxies/inbounds/1")
	})

	t.Run("rule_udp_guard_variants_and_pass_negative", func(t *testing.T) {
		t.Parallel()

		draft := ConfigDraft{
			Profile: Profile{BlockUnsupportedUDP: true},
			Groups: []GroupDraft{
				{Name: "Proxy", Type: GroupSelect, Members: []RefDraft{{Kind: PolicyInbound, InboundID: int64Ptr(1)}}},
				{Name: "Toggle", Type: GroupSelect, Members: []RefDraft{{Kind: PolicyPass}, {Kind: PolicyGroup, GroupIdx: intPtr(0)}}},
			},
			Rules: []RuleDraft{
				// 0: plain DOMAIN-SUFFIX -> AND guard
				{Type: RuleDomainSuffix, Value: strPtr("example.com"), Target: &RefDraft{Kind: PolicyGroup, GroupIdx: intPtr(0)}},
				// 1: IP-CIDR with no-resolve -> SUB-RULE guard
				{Type: RuleIPCIDR, Value: strPtr("1.1.1.0/24"), NoResolve: boolPtr(true), Target: &RefDraft{Kind: PolicyGroup, GroupIdx: intPtr(0)}},
				// 2: AND with nested no-resolve child -> SUB-RULE guard
				{
					Type: RuleAnd,
					Children: []RuleDraft{
						{Type: RuleDomainSuffix, Value: strPtr("corp.local")},
						{Type: RuleIPCIDR, Value: strPtr("10.0.0.0/8"), NoResolve: boolPtr(true)},
					},
					Target: &RefDraft{Kind: PolicyGroup, GroupIdx: intPtr(0)},
				},
				// 3: target can PASS -> no UDP guard
				{Type: RuleDomainSuffix, Value: strPtr("pass.example"), Target: &RefDraft{Kind: PolicyGroup, GroupIdx: intPtr(1)}},
				// 4: target is DIRECT -> no UDP guard
				{Type: RuleDomainSuffix, Value: strPtr("direct.example"), Target: &RefDraft{Kind: PolicyDirect}},
				// 5: MATCH -> NETWORK,UDP,REJECT guard
				{Type: RuleMatch, Target: &RefDraft{Kind: PolicyGroup, GroupIdx: intPtr(0)}},
			},
		}

		got := AnalyzeInfos(draft, inbounds)
		require.Len(t, got, 4)
		assertValidDiagnostics(t, got)

		assert.Equal(t, CodeInfoUDPGuardAND, got[0].Code)
		assert.Equal(t, 0, *got[0].RuleIdx)
		assert.Equal(t, "UDP guard", got[0].Title)
		assert.Contains(t, got[0].Message, "DOMAIN-SUFFIX")

		assert.Equal(t, CodeInfoUDPGuardSubRule, got[1].Code)
		assert.Equal(t, 1, *got[1].RuleIdx)
		assert.Contains(t, got[1].Message, "SUB-RULE")

		assert.Equal(t, CodeInfoUDPGuardSubRule, got[2].Code)
		assert.Equal(t, 2, *got[2].RuleIdx)
		assert.Contains(t, got[2].Message, "AND")

		assert.Equal(t, CodeInfoUDPGuardMatch, got[3].Code)
		assert.Equal(t, 5, *got[3].RuleIdx)
		assert.Contains(t, got[3].Message, "NETWORK,UDP,REJECT")
	})
}

func TestMessageTemplatesInvariant(t *testing.T) {
	t.Parallel()

	allCodes := []string{
		// Warnings
		CodeNoMatchRule,
		CodeLastRuleNotMatch,
		CodeUnreachableAfter,
		CodeUDPLeakPassGroup,
		CodeUDPLeakPassRule,
		// Exported errors
		CodeAliasConflict,
		CodeProviderNameTaken,
		CodeGeneratedKeyPresent,
		CodeValidationError,
		// Info codes
		CodeInfoHiddenGlobal,
		CodeInfoOrderedWrappersNamed,
		CodeInfoOrderedWrappersAnon,
		CodeInfoStaticAliasWrappers,
		CodeInfoDirectInboundWrapper,
		CodeInfoUDPGuardMatch,
		CodeInfoUDPGuardSubRule,
		CodeInfoUDPGuardAND,
		// Internal error codes
		codeInboundAliasRef,
		codeInboundAliasInvalid,
		codeProfileTitleEmpty,
		codeProfileTitleInvalid,
		codeProfileFilenameEmpty,
		codeProfileFilenameInvalid,
		codeProfileUpdateInterval,
		codeProfileProxiesInterval,
		codeGroupNameTaken,
		codeGroupCycle,
		codeGroupNameEmpty,
		codeGroupNameInvalid,
		codeGroupUnknownType,
		codeGroupNoMembers,
		codeGroupFieldNotAllowed,
		codeGroupURLInvalid,
		codeGroupIntervalInvalid,
		codeGroupToleranceInvalid,
		codeGroupMultipleDefaults,
		codeMemberAliasInvalid,
		codeGroupRefRange,
		codeBadRef,
		codeUnknownRuleType,
		codeRuleValueRequired,
		codeRuleValueInvalid,
		codeRulePayloadNotAllowed,
		codeNoResolveUnsupported,
		codeProviderRefRange,
		codeChildrenNotAllowed,
		codeNotArity,
		codeLogicalArity,
		codeMatchChild,
		codeTargetRequired,
		codeChildTarget,
		codeRuleDepthExceeded,
		codeProviderNameEmpty,
		codeProviderNameInvalid,
		codeProviderIntervalInvalid,
		codeProviderMirrorInterval,
		codeProviderAuthoredURLSet,
		codeProviderAuthoredNeedsRules,
		codeProviderMatcherInvalid,
		codeProviderBadBehavior,
		codeProviderBadFormat,
		codeProviderURLEmpty,
		codeProviderURLInvalid,
		codeProviderBadSource,
		codeBaseYAMLTooLarge,
		codeBaseYAMLInvalid,
	}

	assert.Len(t, messageTemplates, len(allCodes), "allCodes must stay in sync with messageTemplates")

	for _, code := range allCodes {
		tpl, ok := messageTemplates[code]
		require.True(t, ok, "code %q missing from messageTemplates", code)
		assert.NotEmpty(t, strings.TrimSpace(tpl.Title), "code %q has empty Title", code)
		assert.NotEmpty(t, strings.TrimSpace(tpl.Template), "code %q has empty Template", code)
		assert.Equal(t, tpl.Title, DiagnosticTitle(code), "DiagnosticTitle(%q) mismatch", code)
	}

	assert.Equal(t, "Validation error", DiagnosticTitle("unknown_code_fallback"))
}
