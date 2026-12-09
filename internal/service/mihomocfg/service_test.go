package mihomocfg

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/mihomo"
	"github.com/postlog/subgen/internal/utils"
)

func buildConfigsStoreMock(ctrl *gomock.Controller, setup func(m *MockconfigsStore)) *MockconfigsStore {
	m := NewMockconfigsStore(ctrl)
	if setup != nil {
		setup(m)
	}

	return m
}

func buildRoutingStoreMock(ctrl *gomock.Controller, setup func(m *MockroutingStore)) *MockroutingStore {
	m := NewMockroutingStore(ctrl)
	if setup != nil {
		setup(m)
	}

	return m
}

func buildUsersStoreMock(ctrl *gomock.Controller, setup func(m *MockusersStore)) *MockusersStore {
	m := NewMockusersStore(ctrl)
	if setup != nil {
		setup(m)
	}

	return m
}

func TestService_Validate(t *testing.T) {
	t.Parallel()

	t.Run("valid_draft", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		routing := buildRoutingStoreMock(ctrl, func(m *MockroutingStore) {
			m.EXPECT().ValidateInboundAliases(gomock.Any(), gomock.Any()).Return(nil)
		})

		issues, err := New(nil, routing, nil).Validate(t.Context(), mihomo.ConfigDraft{
			BaseYAML: "mixed-port: 7890\n",
			Profile:  mihomo.Profile{Title: "subgen", Filename: "subgen.yaml", UpdateInterval: 24, ProxiesInterval: 3600},
		})
		require.NoError(t, err)
		assert.Empty(t, issues)
	})

	t.Run("rejects_generated_key_and_bad_provider_url", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		routing := buildRoutingStoreMock(ctrl, func(m *MockroutingStore) {
			m.EXPECT().ValidateInboundAliases(gomock.Any(), gomock.Any()).Return(nil)
		})

		issues, err := New(nil, routing, nil).Validate(t.Context(), mihomo.ConfigDraft{
			BaseYAML: "proxies: []\n",
			Providers: []mihomo.RuleProvider{
				{Name: "p1", Behavior: "domain", Format: "text", URL: "file:///etc/passwd", Interval: 3600},
			},
			Profile: mihomo.Profile{Title: "subgen", Filename: "subgen.yaml", UpdateInterval: 24, ProxiesInterval: 3600},
		})
		require.NoError(t, err)
		assert.Len(t, issues, 2)
	})

	t.Run("rejects_ordered_inbound_before_group", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		routing := buildRoutingStoreMock(ctrl, func(m *MockroutingStore) {
			m.EXPECT().ValidateInboundAliases(gomock.Any(), gomock.Any()).Return(nil)
		})

		issues, err := New(nil, routing, nil).Validate(t.Context(), mihomo.ConfigDraft{
			Groups: []mihomo.GroupDraft{
				{Name: "Sub", Type: mihomo.GroupSelect, Members: []mihomo.RefDraft{{Kind: mihomo.PolicyDirect}}},
				{
					Name: "Auto", Type: mihomo.GroupFallback,
					Members: []mihomo.RefDraft{
						{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr(int64(1))},
						{Kind: mihomo.PolicyGroup, GroupIdx: utils.Ptr(0)},
					},
				},
			},
			Profile: mihomo.Profile{Title: "subgen", Filename: "subgen.yaml", UpdateInterval: 24, ProxiesInterval: 3600},
		})
		require.NoError(t, err)
		require.Len(t, issues, 1)
		assert.Equal(t, "validation_error", issues[0].Code)

		issue, ok := ClassifyValidationErr(mihomo.ErrGroupInboundBeforeStatic)
		assert.True(t, ok)
		assert.Equal(t, issues[0].Message, issue.Message)
	})
}

func TestService_Save_And_Patch(t *testing.T) {
	t.Parallel()

	t.Run("save_revision_mismatch", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		configs := buildConfigsStoreMock(ctrl, func(m *MockconfigsStore) {
			m.EXPECT().EnsureBaseConfigID(gomock.Any(), entity.ConfigKindMihomo).Return(int64(1), nil)
		})
		routing := buildRoutingStoreMock(ctrl, func(m *MockroutingStore) {
			m.EXPECT().SaveMihomoConfigIfRevision(gomock.Any(), int64(1), utils.Ptr(int64(2)), gomock.Any()).
				Return(int64(5), false, entity.ErrRevisionMismatch)
		})

		res, err := New(configs, routing, nil).Save(t.Context(), nil, utils.Ptr(int64(2)), mihomo.ConfigDraft{
			Profile: mihomo.Profile{Title: "subgen", Filename: "subgen.yaml", UpdateInterval: 24, ProxiesInterval: 3600},
		})
		assert.ErrorIs(t, err, entity.ErrRevisionMismatch)
		assert.Equal(t, int64(5), res.CurrentRevision)
	})

	t.Run("patch_overlays_base_yaml_only", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		configs := buildConfigsStoreMock(ctrl, func(m *MockconfigsStore) {
			m.EXPECT().EnsureBaseConfigID(gomock.Any(), entity.ConfigKindMihomo).Return(int64(1), nil)
		})
		routing := buildRoutingStoreMock(ctrl, func(m *MockroutingStore) {
			m.EXPECT().EditorProfile(gomock.Any(), (*int64)(nil)).Return(
				mihomo.SubscriptionProfile{
					BaseYAML: "mixed-port: 7890\n",
					Profile:  mihomo.Profile{Title: "subgen", Filename: "subgen.yaml", UpdateInterval: 24, ProxiesInterval: 3600},
				},
				entity.ConfigVersion{ID: 1, Revision: 3},
				nil,
			)
			m.EXPECT().SaveMihomoConfigIfRevision(gomock.Any(), int64(1), (*int64)(nil), gomock.Any()).
				DoAndReturn(func(_ any, _ int64, _ *int64, d mihomo.ConfigDraft) (int64, bool, error) {
					assert.Equal(t, "mixed-port: 7891\n", d.BaseYAML)
					assert.Equal(t, "subgen", d.Profile.Title)

					return 4, true, nil
				})
		})

		res, err := New(configs, routing, nil).Patch(t.Context(), nil, nil, PatchInput{
			BaseYAML: utils.Ptr("mixed-port: 7891\n"),
		})
		require.NoError(t, err)
		assert.Equal(t, int64(4), res.Revision)
		assert.True(t, res.Changed)
	})
}

func TestService_Get(t *testing.T) {
	t.Parallel()

	t.Run("custom_config_includes_assigned_inbounds", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		uid := int64(7)
		routing := buildRoutingStoreMock(ctrl, func(m *MockroutingStore) {
			m.EXPECT().EditorProfile(gomock.Any(), utils.Ptr(uid)).Return(
				mihomo.SubscriptionProfile{
					BaseYAML: "mixed-port: 7890\n",
					Profile:  mihomo.Profile{Title: "custom", Filename: "custom.yaml", UpdateInterval: 12, ProxiesInterval: 1800},
				},
				entity.ConfigVersion{ID: 9, Revision: 2},
				nil,
			)
		})
		users := buildUsersStoreMock(ctrl, func(m *MockusersStore) {
			m.EXPECT().Get(gomock.Any(), uid).Return(&entity.User{
				ID: uid,
				Connections: []entity.Connection{
					{InboundID: 11},
					{InboundID: 22},
				},
			}, nil)
		})

		view, err := New(nil, routing, users).Get(t.Context(), utils.Ptr(uid), false)
		require.NoError(t, err)
		assert.Equal(t, "custom", view.Scope)
		assert.Equal(t, int64(9), view.ConfigID)
		assert.Equal(t, int64(2), view.Revision)
		assert.Equal(t, []int64{11, 22}, view.AssignedInboundIDs)
	})

	t.Run("missing_custom_returns_not_found_without_fallback", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		uid := int64(7)
		routing := buildRoutingStoreMock(ctrl, func(m *MockroutingStore) {
			m.EXPECT().EditorProfile(gomock.Any(), utils.Ptr(uid)).Return(
				mihomo.SubscriptionProfile{},
				entity.ConfigVersion{},
				nil,
			)
		})

		_, err := New(nil, routing, nil).Get(t.Context(), utils.Ptr(uid), false)
		assert.ErrorIs(t, err, entity.ErrUserConfigNotFound)
	})
}

func TestService_Validate_MultipleMatchAndPassUDPGuard(t *testing.T) {
	t.Parallel()

	ctrl := gomock.NewController(t)
	routing := buildRoutingStoreMock(ctrl, func(m *MockroutingStore) {
		m.EXPECT().ValidateInboundAliases(gomock.Any(), gomock.Any()).Return(nil)
	})

	issues, err := New(nil, routing, nil).Validate(t.Context(), mihomo.ConfigDraft{
		Profile: mihomo.Profile{
			Title:               "subgen",
			Filename:            "subgen.yaml",
			UpdateInterval:      24,
			ProxiesInterval:     1800,
			BlockUnsupportedUDP: true,
		},
		Groups: []mihomo.GroupDraft{
			{Name: "PassHelper", Type: mihomo.GroupSelect, Members: []mihomo.RefDraft{{Kind: mihomo.PolicyPass}}},
			{Name: "Toggle", Type: mihomo.GroupSelect, Members: []mihomo.RefDraft{
				{Kind: mihomo.PolicyGroup, GroupIdx: utils.Ptr(0)},
				{Kind: mihomo.PolicyDirect},
			}},
			{Name: "Default", Type: mihomo.GroupSelect, Members: []mihomo.RefDraft{{Kind: mihomo.PolicyDirect}}},
		},
		Rules: []mihomo.RuleDraft{
			{Type: mihomo.RuleMatch, Target: &mihomo.RefDraft{Kind: mihomo.PolicyGroup, GroupIdx: utils.Ptr(1)}},
			{Type: mihomo.RuleDomainSuffix, Value: utils.Ptr("example.com"), Target: &mihomo.RefDraft{Kind: mihomo.PolicyGroup, GroupIdx: utils.Ptr(2)}},
			{Type: mihomo.RuleMatch, Target: &mihomo.RefDraft{Kind: mihomo.PolicyGroup, GroupIdx: utils.Ptr(2)}},
		},
	})
	require.NoError(t, err)
	assert.Empty(t, issues)
}
