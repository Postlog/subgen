package mihomo

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/postlog/subgen/internal/entity"
	mcpserver "github.com/postlog/subgen/internal/mcp/server"
	"github.com/postlog/subgen/internal/mihomo"
	configsRepo "github.com/postlog/subgen/internal/repository/configs"
	"github.com/postlog/subgen/internal/service/mihomocfg"
	"github.com/postlog/subgen/internal/utils"
)

func buildServiceMock(ctrl *gomock.Controller, setup func(m *MockmihomoConfigService)) *MockmihomoConfigService {
	m := NewMockmihomoConfigService(ctrl)
	if setup != nil {
		setup(m)
	}

	return m
}

func TestTools_GetSchema(t *testing.T) {
	t.Parallel()

	// Also verify all 8 tools register cleanly with go-sdk JSON schema reflection (no cycles).
	New(nil).Register(mcpserver.NewServer("test"))

	_, out, err := New(nil).GetMihomoSchema(t.Context(), nil, GetSchemaInput{})
	require.NoError(t, err)
	assert.NotEmpty(t, out.Actions)
	assert.Equal(t, []string{"authored", "external"}, out.RuleProvider.Sources)
	assert.NotEmpty(t, out.ProxyGroup.Types)
	assert.NotEmpty(t, out.Rules.Types)
	assert.Contains(t, out.GeneratedKeys, "proxies")

	actionsByKind := map[string]SchemaActionItem{}
	for _, a := range out.Actions {
		actionsByKind[a.Kind] = a
	}

	assert.True(t, actionsByKind["direct"].CanLiveInProvider)
	assert.True(t, actionsByKind["reject"].CanLiveInProvider)
	assert.False(t, actionsByKind["pass"].CanLiveInProvider)
	assert.False(t, actionsByKind["reject-drop"].CanLiveInProvider)

	groupsByType := map[string]SchemaGroupTypeItem{}
	for _, g := range out.ProxyGroup.Types {
		groupsByType[g.Type] = g
	}

	assert.True(t, groupsByType["select"].PreservesOrder)
	assert.True(t, groupsByType["fallback"].PreservesOrder)
	assert.True(t, groupsByType["relay"].PreservesOrder)
	assert.False(t, groupsByType["url-test"].PreservesOrder)
	assert.False(t, groupsByType["load-balance"].PreservesOrder)
}

func TestTools_ListGetValidateSavePatchCustoms(t *testing.T) {
	t.Parallel()

	t.Run("list_customs", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		svc := buildServiceMock(ctrl, func(m *MockmihomoConfigService) {
			m.EXPECT().ListCustoms(gomock.Any()).Return(
				&configsRepo.ConfigMeta{ConfigID: 1, Revision: 4},
				[]configsRepo.ConfigMeta{{ConfigID: 2, UserID: utils.Ptr(int64(7)), UserName: "alice", Revision: 2}},
				nil,
			)
		})

		_, out, err := New(svc).ListMihomoCustomConfigs(t.Context(), nil, ListCustomsInput{})
		require.NoError(t, err)
		assert.True(t, out.Base.Exists)
		assert.Equal(t, int64(4), out.Base.Revision)
		require.Len(t, out.Customs, 1)
		assert.Equal(t, "alice", out.Customs[0].UserName)
	})

	t.Run("validate_returns_structured_issues", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		svc := buildServiceMock(ctrl, func(m *MockmihomoConfigService) {
			m.EXPECT().Validate(gomock.Any(), (*int64)(nil), gomock.Any()).Return(mihomocfg.ValidationResult{
				Errors: []mihomo.Diagnostic{
					{Section: mihomo.SectionAliases, Code: "alias_conflict", Title: "Alias conflict", Message: "duplicate proxy name", ConflictName: "RU1"},
				},
				Warnings: []mihomo.Diagnostic{
					{Section: mihomo.SectionRules, Code: mihomo.CodeNoMatchRule, Title: "No MATCH rule", Message: "No MATCH rule — add a catch-all at the end."},
				},
				Infos: []mihomo.Diagnostic{
					{Section: mihomo.SectionProfile, Code: mihomo.CodeInfoHiddenGlobal, Title: "Hidden GLOBAL", Message: "Renderer synthesizes a hidden GLOBAL select group."},
				},
			}, nil)
		})

		_, out, err := New(svc).ValidateMihomoConfig(t.Context(), nil, ValidateConfigInput{
			ProfileTitle:          "subgen",
			Filename:              "subgen.yaml",
			ProfileUpdateInterval: 24,
		})
		require.NoError(t, err)
		assert.False(t, out.Valid)
		require.Len(t, out.Errors, 1)
		assert.Equal(t, "RU1", out.Errors[0].ConflictName)
		assert.Equal(t, "aliases", out.Errors[0].Section)
		assert.Equal(t, "Alias conflict", out.Errors[0].Title)
		require.Len(t, out.Warnings, 1)
		assert.Equal(t, mihomo.CodeNoMatchRule, out.Warnings[0].Code)
		assert.Equal(t, "No MATCH rule", out.Warnings[0].Title)
		require.Len(t, out.Infos, 1)
		assert.Equal(t, mihomo.CodeInfoHiddenGlobal, out.Infos[0].Code)
		assert.Equal(t, "Hidden GLOBAL", out.Infos[0].Title)
	})

	t.Run("save_revision_mismatch_returns_tool_error", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		svc := buildServiceMock(ctrl, func(m *MockmihomoConfigService) {
			m.EXPECT().Save(gomock.Any(), (*int64)(nil), utils.Ptr(int64(1)), gomock.Any()).
				Return(mihomocfg.SaveResult{CurrentRevision: 3}, entity.ErrRevisionMismatch)
		})

		_, _, err := New(svc).SaveMihomoConfig(t.Context(), nil, SaveConfigInput{
			ExpectedRevision:      utils.Ptr(int64(1)),
			ProfileTitle:          "subgen",
			Filename:              "subgen.yaml",
			ProfileUpdateInterval: 24,
		})

		var te *mcpserver.ToolError
		require.ErrorAs(t, err, &te)
		assert.Equal(t, mcpserver.ErrCodeRevisionMismatch, te.Code)
		assert.Equal(t, int64(3), te.Details["current_revision"])
	})

	t.Run("patch_and_customs", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		svc := buildServiceMock(ctrl, func(m *MockmihomoConfigService) {
			m.EXPECT().Patch(gomock.Any(), (*int64)(nil), (*int64)(nil), gomock.Any()).
				Return(mihomocfg.SaveResult{Scope: "base", ConfigID: 1, Revision: 5, Changed: true}, nil)
			m.EXPECT().CreateCustom(gomock.Any(), int64(7)).Return(int64(2), int64(1), nil)
			m.EXPECT().DeleteCustom(gomock.Any(), int64(7)).Return(nil)
			m.EXPECT().Get(gomock.Any(), (*int64)(nil), false).Return(mihomocfg.ConfigView{
				Scope:    "base",
				ConfigID: 1,
				Revision: 5,
				Draft: mihomo.ConfigDraft{
					Profile: mihomo.Profile{Title: "subgen", Filename: "subgen.yaml", UpdateInterval: 24, ProxiesInterval: 1800},
				},
			}, nil)
		})

		tools := New(svc)

		_, pOut, err := tools.PatchMihomoConfig(t.Context(), nil, PatchConfigInput{
			BaseYAML:        utils.Ptr("mixed-port: 7890\n"),
			ProxiesInterval: utils.Ptr(1800),
		})
		require.NoError(t, err)
		assert.Equal(t, int64(5), pOut.Revision)

		_, gOut, err := tools.GetMihomoConfig(t.Context(), nil, GetConfigInput{})
		require.NoError(t, err)
		assert.Equal(t, "base", gOut.Scope)
		assert.Equal(t, 1800, gOut.ProxiesInterval)

		_, cOut, err := tools.CreateMihomoCustomConfig(t.Context(), nil, CreateCustomInput{UserID: 7})
		require.NoError(t, err)
		assert.True(t, cOut.Created)

		_, dOut, err := tools.DeleteMihomoCustomConfig(t.Context(), nil, DeleteCustomInput{UserID: 7})
		require.NoError(t, err)
		assert.True(t, dOut.Deleted)
	})

	t.Run("authored_rule_provider_roundtrip", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		svc := buildServiceMock(ctrl, func(m *MockmihomoConfigService) {
			m.EXPECT().Save(gomock.Any(), (*int64)(nil), (*int64)(nil), gomock.Any()).
				DoAndReturn(func(_ any, _ *int64, _ *int64, d mihomo.ConfigDraft) (mihomocfg.SaveResult, error) {
					require.Len(t, d.Providers, 1)
					assert.Equal(t, mihomo.RuleProviderAuthored, d.Providers[0].Source)
					assert.Equal(t, "classical", d.Providers[0].Behavior)
					assert.Equal(t, "text", d.Providers[0].Format)
					assert.False(t, d.Providers[0].Mirror)
					assert.Nil(t, d.Providers[0].ProxyIDs)
					require.Len(t, d.Providers[0].Matchers, 1)
					assert.Equal(t, mihomo.RuleDomainSuffix, d.Providers[0].Matchers[0].Type)
					require.NotNil(t, d.Providers[0].Matchers[0].Value)
					assert.Equal(t, "example.org", *d.Providers[0].Matchers[0].Value)

					return mihomocfg.SaveResult{Scope: "base", ConfigID: 1, Revision: 2, Changed: true}, nil
				})
		})

		_, out, err := New(svc).SaveMihomoConfig(t.Context(), nil, SaveConfigInput{
			Providers: []ProviderDTO{
				{
					Name:     "local-direct",
					Source:   "authored",
					Interval: 3600,
					ProxyIDs: []int64{9}, // ignored for authored providers
					Matchers: []map[string]any{
						{"type": "DOMAIN-SUFFIX", "value": "example.org"},
					},
				},
			},
			ProfileTitle:          "subgen",
			Filename:              "subgen.yaml",
			ProfileUpdateInterval: 24,
		})
		require.NoError(t, err)
		assert.True(t, out.Saved)
	})

	t.Run("save_mirrored_external_provider_proxy_ids", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		svc := buildServiceMock(ctrl, func(m *MockmihomoConfigService) {
			m.EXPECT().Save(gomock.Any(), (*int64)(nil), (*int64)(nil), gomock.Any()).
				DoAndReturn(func(_ any, _ *int64, _ *int64, d mihomo.ConfigDraft) (mihomocfg.SaveResult, error) {
					require.Len(t, d.Providers, 2)
					assert.Equal(t, []int64{4, 5}, d.Providers[0].ProxyIDs)
					assert.Nil(t, d.Providers[1].ProxyIDs) // non-mirrored clears proxy_ids

					return mihomocfg.SaveResult{Scope: "base", ConfigID: 1, Revision: 3, Changed: true}, nil
				})
		})

		_, out, err := New(svc).SaveMihomoConfig(t.Context(), nil, SaveConfigInput{
			Providers: []ProviderDTO{
				{
					Name:     "mirrored",
					Source:   "external",
					Behavior: "domain",
					Format:   "mrs",
					URL:      "https://example.com/a.mrs",
					Interval: 3600,
					Mirror:   true,
					ProxyIDs: []int64{4, 5},
				},
				{
					Name:     "direct-fetch",
					Source:   "external",
					Behavior: "domain",
					Format:   "mrs",
					URL:      "https://example.com/b.mrs",
					Interval: 3600,
					Mirror:   false,
					ProxyIDs: []int64{4},
				},
			},
			ProfileTitle:          "subgen",
			Filename:              "subgen.yaml",
			ProfileUpdateInterval: 24,
		})
		require.NoError(t, err)
		assert.True(t, out.Saved)
	})

	t.Run("group_hidden_roundtrip", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		svc := buildServiceMock(ctrl, func(m *MockmihomoConfigService) {
			m.EXPECT().Save(gomock.Any(), (*int64)(nil), (*int64)(nil), gomock.Any()).
				DoAndReturn(func(_ any, _ *int64, _ *int64, d mihomo.ConfigDraft) (mihomocfg.SaveResult, error) {
					require.Len(t, d.Groups, 2)
					assert.False(t, d.Groups[0].Hidden)
					assert.True(t, d.Groups[1].Hidden)

					return mihomocfg.SaveResult{Scope: "base", ConfigID: 1, Revision: 4, Changed: true}, nil
				})
			m.EXPECT().Get(gomock.Any(), (*int64)(nil), false).Return(mihomocfg.ConfigView{
				Scope:    "base",
				ConfigID: 1,
				Revision: 4,
				Draft: mihomo.ConfigDraft{
					Groups: []mihomo.GroupDraft{
						{Name: "Blocked", Type: mihomo.GroupSelect, Hidden: false},
						{Name: "YouTubeAuto", Type: mihomo.GroupFallback, Hidden: true},
					},
					Profile: mihomo.Profile{Title: "subgen", Filename: "subgen.yaml", UpdateInterval: 24, ProxiesInterval: 1800},
				},
			}, nil)
		})

		tools := New(svc)

		_, sOut, err := tools.SaveMihomoConfig(t.Context(), nil, SaveConfigInput{
			Groups: []GroupDTO{
				{Name: "Blocked", Type: "select", Members: []GroupMemberDTO{{Kind: "direct"}}},
				{Name: "YouTubeAuto", Type: "fallback", Hidden: true, Members: []GroupMemberDTO{{Kind: "group", GroupIdx: utils.Ptr(0)}}},
			},
			ProfileTitle:          "subgen",
			Filename:              "subgen.yaml",
			ProfileUpdateInterval: 24,
		})
		require.NoError(t, err)
		assert.True(t, sOut.Saved)

		_, gOut, err := tools.GetMihomoConfig(t.Context(), nil, GetConfigInput{})
		require.NoError(t, err)
		require.Len(t, gOut.Groups, 2)
		assert.False(t, gOut.Groups[0].Hidden)
		assert.True(t, gOut.Groups[1].Hidden)
	})

	t.Run("validate_and_save_multiple_match_pass_udp_guard", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		svc := buildServiceMock(ctrl, func(m *MockmihomoConfigService) {
			m.EXPECT().Validate(gomock.Any(), (*int64)(nil), gomock.Any()).
				DoAndReturn(func(_ any, _ *int64, d mihomo.ConfigDraft) (mihomocfg.ValidationResult, error) {
					assert.True(t, d.Profile.BlockUnsupportedUDP)
					require.Len(t, d.Rules, 3)
					assert.Equal(t, mihomo.RuleMatch, d.Rules[0].Type)
					assert.Equal(t, mihomo.RuleMatch, d.Rules[2].Type)

					return mihomocfg.ValidationResult{}, nil
				})
			m.EXPECT().Save(gomock.Any(), (*int64)(nil), (*int64)(nil), gomock.Any()).
				DoAndReturn(func(_ any, _ *int64, _ *int64, d mihomo.ConfigDraft) (mihomocfg.SaveResult, error) {
					assert.True(t, d.Profile.BlockUnsupportedUDP)
					require.Len(t, d.Rules, 3)

					return mihomocfg.SaveResult{Scope: "base", ConfigID: 1, Revision: 6, Changed: true}, nil
				})
		})

		tools := New(svc)
		groups := []GroupDTO{
			{Name: "Toggle", Type: "select", Members: []GroupMemberDTO{{Kind: "pass"}, {Kind: "direct"}}},
			{Name: "Default", Type: "select", Members: []GroupMemberDTO{{Kind: "direct"}}},
		}
		rules := []RuleDTO{
			{Type: "MATCH", Target: &PolicyRefDTO{Kind: "group", GroupIdx: utils.Ptr(0)}},
			{Type: "DOMAIN-SUFFIX", Value: utils.Ptr("example.com"), Target: &PolicyRefDTO{Kind: "group", GroupIdx: utils.Ptr(1)}},
			{Type: "MATCH", Target: &PolicyRefDTO{Kind: "group", GroupIdx: utils.Ptr(1)}},
		}

		_, vOut, err := tools.ValidateMihomoConfig(t.Context(), nil, ValidateConfigInput{
			BlockUnsupportedUDP:   true,
			Groups:                groups,
			Rules:                 rules,
			ProfileTitle:          "subgen",
			Filename:              "subgen.yaml",
			ProfileUpdateInterval: 24,
		})
		require.NoError(t, err)
		assert.True(t, vOut.Valid)
		assert.Empty(t, vOut.Errors)

		_, sOut, err := tools.SaveMihomoConfig(t.Context(), nil, SaveConfigInput{
			BlockUnsupportedUDP:   true,
			Groups:                groups,
			Rules:                 rules,
			ProfileTitle:          "subgen",
			Filename:              "subgen.yaml",
			ProfileUpdateInterval: 24,
		})
		require.NoError(t, err)
		assert.True(t, sOut.Saved)
		assert.Equal(t, int64(6), sOut.Revision)
	})
}
