package config_get

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/mihomo"
	"github.com/postlog/subgen/internal/oas"
	"github.com/postlog/subgen/internal/utils"
)

func TestHandler_ConfigGet(t *testing.T) {
	internalErr := errors.New("db down")

	tt := []struct {
		name   string
		params oas.ConfigGetParams

		buildRoutingMock func(m *MockroutingRepo)

		result oas.ConfigGetRes
		err    error
	}{
		{
			name:   "success.base_empty",
			params: oas.ConfigGetParams{},
			buildRoutingMock: func(m *MockroutingRepo) {
				m.EXPECT().EditorProfile(gomock.Any(), (*int64)(nil)).Return(mihomo.SubscriptionProfile{}, entity.ConfigVersion{}, nil)
			},
			// No config row yet → empty config means empty: profile knobs come back
			// zero-valued, no default substitution here.
			result: &oas.MihomoConfig{
				Revision:  oas.NewOptInt64(0),
				Groups:    []oas.MihomoGroup{},
				Rules:     []oas.MihomoRule{},
				Providers: []oas.MihomoProvider{},
			},
		},
		{
			name:   "success.base_populated",
			params: oas.ConfigGetParams{},
			buildRoutingMock: func(m *MockroutingRepo) {
				m.EXPECT().EditorProfile(gomock.Any(), (*int64)(nil)).Return(mihomo.SubscriptionProfile{
					Rules:    []mihomo.RoutingRule{{Type: mihomo.RuleMatch, Target: &mihomo.PolicyRef{Kind: mihomo.PolicyDirect}}},
					BaseYAML: "mode: rule\n", Profile: mihomo.Profile{HideGlobal: true, BlockUnsupportedUDP: true, Title: "X", Filename: "x.yaml", UpdateInterval: 12, ProxiesInterval: 1800},
				}, entity.ConfigVersion{ID: 7, Revision: 3}, nil)
			},
			result: &oas.MihomoConfig{
				Revision:              oas.NewOptInt64(3),
				HideGlobal:            oas.NewOptBool(true),
				BlockUnsupportedUDP:   oas.NewOptBool(true),
				BaseYAML:              "mode: rule\n",
				Groups:                []oas.MihomoGroup{},
				Rules:                 []oas.MihomoRule{{Type: "MATCH", Target: oas.NewOptPolicyRef(oas.PolicyRef{Kind: "direct"})}},
				Providers:             []oas.MihomoProvider{},
				ProfileTitle:          "X",
				Filename:              "x.yaml",
				ProfileUpdateInterval: 12,
				ProxiesInterval:       1800,
			},
		},
		{
			// A logical rule surfaces its sub-condition tree on the wire (recursively);
			// a RULE-SET sub-condition's provider id becomes its array index.
			name:   "success.logical_rule",
			params: oas.ConfigGetParams{},
			buildRoutingMock: func(m *MockroutingRepo) {
				m.EXPECT().EditorProfile(gomock.Any(), (*int64)(nil)).Return(mihomo.SubscriptionProfile{Rules: []mihomo.RoutingRule{
					{Type: mihomo.RuleAnd, Target: &mihomo.PolicyRef{Kind: mihomo.PolicyRejectDrop}, Children: []mihomo.RoutingRule{
						{Type: mihomo.RuleNetwork, Value: utils.Ptr("UDP")},
						{Type: mihomo.RuleOr, Children: []mihomo.RoutingRule{
							{Type: mihomo.RuleDstPort, Value: utils.Ptr("443")},
							{Type: mihomo.RuleRuleSet, ProviderID: utils.Ptr[int64](9)},
						}},
					}},
					{Type: mihomo.RuleMatch, Target: &mihomo.PolicyRef{Kind: mihomo.PolicyDirect}},
				}, Providers: []mihomo.RuleProvider{
					{ID: 9, Name: "ads", Source: mihomo.RuleProviderExternal},
					{
						ID: 10, Name: "own", Source: mihomo.RuleProviderAuthored, Behavior: "classical", Format: "text",
						Matchers: []mihomo.RoutingRule{
							{Type: mihomo.RuleIPCIDR, Value: utils.Ptr("10.0.0.0/8"), NoResolve: utils.Ptr(true)},
						},
					},
				}}, entity.ConfigVersion{ID: 7, Revision: 1}, nil)
			},
			result: &oas.MihomoConfig{
				Revision:            oas.NewOptInt64(1),
				HideGlobal:          oas.NewOptBool(false),
				BlockUnsupportedUDP: oas.NewOptBool(false),
				Groups:              []oas.MihomoGroup{},
				Rules: []oas.MihomoRule{
					{Type: "AND", Target: oas.NewOptPolicyRef(oas.PolicyRef{Kind: "reject-drop"}), Children: []oas.MihomoRule{
						{Type: "NETWORK", Value: oas.NewOptString("UDP")},
						{Type: "OR", Children: []oas.MihomoRule{
							{Type: "DST-PORT", Value: oas.NewOptString("443")},
							{Type: "RULE-SET", ProviderIdx: oas.NewOptInt(0)},
						}},
					}},
					{Type: "MATCH", Target: oas.NewOptPolicyRef(oas.PolicyRef{Kind: "direct"})},
				},
				Providers: []oas.MihomoProvider{
					{Name: "ads", Source: oas.NewOptString("external")},
					{
						Name: "own", Source: oas.NewOptString("authored"), Behavior: "classical", Format: "text",
						Matchers: []oas.MihomoRule{
							{Type: "IP-CIDR", Value: oas.NewOptString("10.0.0.0/8"), NoResolve: oas.NewOptBool(true)},
						},
					},
				},
			},
		},
		{
			// A content read that errors must surface (logged) as a 5xx, not be swallowed.
			name:   "error.read_failed",
			params: oas.ConfigGetParams{},
			buildRoutingMock: func(m *MockroutingRepo) {
				m.EXPECT().EditorProfile(gomock.Any(), (*int64)(nil)).Return(mihomo.SubscriptionProfile{}, entity.ConfigVersion{}, internalErr)
			},
			err: internalErr,
		},
		{
			name:   "notfound.user_scope",
			params: oas.ConfigGetParams{User: oas.NewOptInt64(5)},
			buildRoutingMock: func(m *MockroutingRepo) {
				m.EXPECT().EditorProfile(gomock.Any(), utils.Ptr[int64](5)).Return(mihomo.SubscriptionProfile{}, entity.ConfigVersion{}, nil)
			},
			result: &oas.ConfigGetNotFound{},
		},
		{
			name:   "error.internal",
			params: oas.ConfigGetParams{User: oas.NewOptInt64(5)},
			buildRoutingMock: func(m *MockroutingRepo) {
				m.EXPECT().EditorProfile(gomock.Any(), utils.Ptr[int64](5)).Return(mihomo.SubscriptionProfile{}, entity.ConfigVersion{}, internalErr)
			},
			err: internalErr,
		},
	}

	t.Parallel()

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)

			routing := NewMockroutingRepo(ctrl)
			if tc.buildRoutingMock != nil {
				tc.buildRoutingMock(routing)
			}

			res, err := New(routing, nil).ConfigGet(context.Background(), tc.params)

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.result, res)
		})
	}
}
