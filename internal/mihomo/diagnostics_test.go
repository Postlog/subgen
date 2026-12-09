package mihomo

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func intPtr(v int) *int       { return &v }
func int64Ptr(v int64) *int64 { return &v }
func strPtr(v string) *string { return &v }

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
		assert.Equal(t, SectionRules, got[0].Section)
		assert.Equal(t, CodeNoMatchRule, got[0].Code)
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
	})
}

func TestCollectErrors_MultipleSections(t *testing.T) {
	t.Parallel()

	draft := ConfigDraft{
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

	sections := map[DiagnosticSection]int{}
	for _, d := range got {
		sections[d.Section]++
	}

	assert.GreaterOrEqual(t, sections[SectionProfile], 4)
	assert.GreaterOrEqual(t, sections[SectionGroups], 1)
	assert.GreaterOrEqual(t, sections[SectionRules], 1)
	assert.GreaterOrEqual(t, sections[SectionProviders], 1)
	assert.Equal(t, 1, sections[SectionBaseYAML])
}
