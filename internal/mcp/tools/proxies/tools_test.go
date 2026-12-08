package proxies

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/postlog/subgen/internal/entity"
	mcpserver "github.com/postlog/subgen/internal/mcp/server"
	"github.com/postlog/subgen/internal/utils"
)

func buildProxiesServiceMock(ctrl *gomock.Controller, setup func(m *MockproxiesService)) *MockproxiesService {
	m := NewMockproxiesService(ctrl)
	if setup != nil {
		setup(m)
	}

	return m
}

func buildNodesRepoMock(ctrl *gomock.Controller, setup func(m *MocknodesRepo)) *MocknodesRepo {
	m := NewMocknodesRepo(ctrl)
	if setup != nil {
		setup(m)
	}

	return m
}

func TestTools_ListProxies(t *testing.T) {
	t.Parallel()

	sampleList := func(ctrl *gomock.Controller) (*MockproxiesService, *MocknodesRepo) {
		svc := buildProxiesServiceMock(ctrl, func(m *MockproxiesService) {
			m.EXPECT().List(gomock.Any()).Return([]entity.OutboundProxy{
				{
					ID:      1,
					Name:    "RU1 local",
					URL:     "socks5://alice:secret@172.18.0.1:10898",
					Enabled: true,
					NodeIDs: []int64{10},
					RuleProviders: []entity.RuleProviderTarget{
						{ConfigID: 2, Name: "direct-list"},
					},
				},
			}, nil)

			bobID := int64(2)
			m.EXPECT().ListMirroredProviders(gomock.Any()).Return([]entity.MirroredProviderOption{
				{ConfigID: 1, Name: "geo-ru", URL: "https://example.com/ru.mrs"},
				{ConfigID: 2, UserID: &bobID, UserName: "bob", Name: "direct-list", URL: "https://example.com/direct.txt"},
			}, nil)
		})
		nodes := buildNodesRepoMock(ctrl, func(m *MocknodesRepo) {
			m.EXPECT().List(gomock.Any()).Return([]entity.Node{
				{ID: 10, Name: "NL1", PanelBaseURL: "https://nl1.example:2053"},
			}, nil)
		})

		return svc, nodes
	}

	t.Run("default_hides_password_shows_username", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		svc, nodes := sampleList(ctrl)

		_, out, err := New(svc, nodes).ListProxies(t.Context(), nil, ListProxiesInput{})
		require.NoError(t, err)
		require.Len(t, out.Proxies, 1)
		assert.Equal(t, "socks5://172.18.0.1:10898", out.Proxies[0].URL)
		assert.Equal(t, "socks5://alice:•••••@172.18.0.1:10898", out.Proxies[0].RedactedURL)
		assert.Equal(t, "alice", out.Proxies[0].Username)
		assert.True(t, out.Proxies[0].HasPassword)
		assert.Empty(t, out.Proxies[0].Password)
		assert.Equal(t, []int64{10}, out.Proxies[0].NodeIDs)
		assert.Equal(t, []RuleProviderTargetDTO{{ConfigID: 2, Name: "direct-list"}}, out.Proxies[0].RuleProviders)
		require.Len(t, out.Nodes, 1)
		assert.Equal(t, "NL1", out.Nodes[0].Name)
		require.Len(t, out.MirroredProviders, 2)
		assert.Equal(t, "All (base)", out.MirroredProviders[0].ConfigLabel)
		assert.Equal(t, "bob", out.MirroredProviders[1].ConfigLabel)
	})

	t.Run("show_password_requires_admin_scope", func(t *testing.T) {
		t.Parallel()

		ctx := mcpserver.WithScopes(t.Context(), entity.MCPScopeRead)
		_, _, err := New(nil, nil).ListProxies(ctx, nil, ListProxiesInput{ShowPassword: true})

		var te *mcpserver.ToolError
		require.ErrorAs(t, err, &te)
		assert.Equal(t, mcpserver.ErrCodeForbidden, te.Code)
	})

	t.Run("show_password_reveals_with_admin_scope", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		svc, nodes := sampleList(ctrl)
		ctx := mcpserver.WithScopes(t.Context(), entity.MCPScopeAdmin)

		_, out, err := New(svc, nodes).ListProxies(ctx, nil, ListProxiesInput{ShowPassword: true})
		require.NoError(t, err)
		require.Len(t, out.Proxies, 1)
		assert.Equal(t, "alice", out.Proxies[0].Username)
		assert.Equal(t, "secret", out.Proxies[0].Password)
		assert.True(t, out.Proxies[0].HasPassword)
	})
}

func TestTools_SaveProxy(t *testing.T) {
	t.Parallel()

	t.Run("create_composes_username_and_password", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		nodeIDs := []int64{3}
		svc := buildProxiesServiceMock(ctrl, func(m *MockproxiesService) {
			m.EXPECT().Save(gomock.Any(), entity.OutboundProxy{
				Name:    "KZ proxy",
				URL:     "socks5h://bob:p%40ss@127.0.0.1:1080",
				Enabled: true,
				NodeIDs: []int64{3},
			}).Return(int64(5), nil)
			m.EXPECT().Get(gomock.Any(), int64(5)).Return(entity.OutboundProxy{
				ID:      5,
				Name:    "KZ proxy",
				URL:     "socks5h://bob:p%40ss@127.0.0.1:1080",
				Enabled: true,
				NodeIDs: []int64{3},
			}, nil)
		})

		_, out, err := New(svc, nil).SaveProxy(t.Context(), nil, SaveProxyInput{
			Name:     " KZ proxy ",
			URL:      "socks5h://127.0.0.1:1080",
			Username: utils.Ptr("bob"),
			Password: utils.Ptr("p@ss"),
			NodeIDs:  nodeIDs,
		})
		require.NoError(t, err)
		assert.True(t, out.Created)
		assert.Equal(t, int64(5), out.Proxy.ID)
		assert.Equal(t, "socks5h://127.0.0.1:1080", out.Proxy.URL)
		assert.Equal(t, "socks5h://bob:•••••@127.0.0.1:1080", out.Proxy.RedactedURL)
		assert.Equal(t, "bob", out.Proxy.Username)
		assert.True(t, out.Proxy.HasPassword)
		assert.Empty(t, out.Proxy.Password)
	})

	t.Run("update_preserves_url_creds_and_bindings_when_omitted", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		existing := entity.OutboundProxy{
			ID:            5,
			Name:          "Old",
			URL:           "http://u:pass@10.0.0.2:3128",
			Enabled:       true,
			NodeIDs:       []int64{1, 2},
			RuleProviders: []entity.RuleProviderTarget{{ConfigID: 1, Name: "direct"}},
		}
		updated := existing
		updated.Name = "Renamed"
		updated.Enabled = false

		svc := buildProxiesServiceMock(ctrl, func(m *MockproxiesService) {
			m.EXPECT().Get(gomock.Any(), int64(5)).Return(existing, nil)
			m.EXPECT().Save(gomock.Any(), updated).Return(int64(5), nil)
			m.EXPECT().Get(gomock.Any(), int64(5)).Return(updated, nil)
		})

		_, out, err := New(svc, nil).SaveProxy(t.Context(), nil, SaveProxyInput{
			ID:      5,
			Name:    "Renamed",
			Enabled: utils.Ptr(false),
		})
		require.NoError(t, err)
		assert.False(t, out.Created)
		assert.Equal(t, "Renamed", out.Proxy.Name)
		assert.False(t, out.Proxy.Enabled)
		assert.Equal(t, "u", out.Proxy.Username)
		assert.True(t, out.Proxy.HasPassword)
		assert.Empty(t, out.Proxy.Password)
		assert.Equal(t, "http://u:•••••@10.0.0.2:3128", out.Proxy.RedactedURL)
		assert.Equal(t, []int64{1, 2}, out.Proxy.NodeIDs)
	})

	t.Run("update_changing_endpoint_with_saved_password_rejected", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		svc := buildProxiesServiceMock(ctrl, func(m *MockproxiesService) {
			m.EXPECT().Get(gomock.Any(), int64(5)).Return(entity.OutboundProxy{
				ID:      5,
				Name:    "Old",
				URL:     "socks5://u:secret@10.0.0.2:1080",
				Enabled: true,
			}, nil)
		})

		_, _, err := New(svc, nil).SaveProxy(t.Context(), nil, SaveProxyInput{
			ID:   5,
			Name: "Old",
			URL:  "socks5://attacker.example:1080",
		})

		var te *mcpserver.ToolError
		require.ErrorAs(t, err, &te)
		assert.Equal(t, mcpserver.ErrCodeValidation, te.Code)
	})

	t.Run("conflict_and_validation_map_to_tool_errors", func(t *testing.T) {
		t.Parallel()

		cases := []struct {
			name     string
			err      error
			wantCode string
		}{
			{name: "name_taken", err: entity.ErrProxyNameTaken, wantCode: mcpserver.ErrCodeConflict},
			{name: "not_found", err: entity.ErrProxyNotFound, wantCode: mcpserver.ErrCodeNotFound},
			{name: "bad_name", err: entity.ErrValidationProxyName, wantCode: mcpserver.ErrCodeValidation},
			{name: "bad_url", err: entity.ErrValidationProxyURL, wantCode: mcpserver.ErrCodeValidation},
			{name: "bad_target", err: entity.ErrValidationProxyTarget, wantCode: mcpserver.ErrCodeValidation},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				ctrl := gomock.NewController(t)
				svc := buildProxiesServiceMock(ctrl, func(m *MockproxiesService) {
					m.EXPECT().Save(gomock.Any(), gomock.Any()).Return(int64(0), tc.err)
				})

				_, _, err := New(svc, nil).SaveProxy(t.Context(), nil, SaveProxyInput{
					Name: "X",
					URL:  "socks5://127.0.0.1:1080",
				})

				var te *mcpserver.ToolError
				require.ErrorAs(t, err, &te)
				assert.Equal(t, tc.wantCode, te.Code)
			})
		}
	})
}

func TestTools_DeleteProxy(t *testing.T) {
	t.Parallel()

	t.Run("ok", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		svc := buildProxiesServiceMock(ctrl, func(m *MockproxiesService) {
			m.EXPECT().Delete(gomock.Any(), int64(4)).Return(nil)
		})

		_, out, err := New(svc, nil).DeleteProxy(t.Context(), nil, DeleteProxyInput{ID: 4})
		require.NoError(t, err)
		assert.True(t, out.Deleted)
		assert.Equal(t, int64(4), out.ID)
	})

	t.Run("not_found", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		svc := buildProxiesServiceMock(ctrl, func(m *MockproxiesService) {
			m.EXPECT().Delete(gomock.Any(), int64(99)).Return(entity.ErrProxyNotFound)
		})

		_, _, err := New(svc, nil).DeleteProxy(t.Context(), nil, DeleteProxyInput{ID: 99})

		var te *mcpserver.ToolError
		require.ErrorAs(t, err, &te)
		assert.Equal(t, mcpserver.ErrCodeNotFound, te.Code)
	})
}

func TestTools_TestProxy(t *testing.T) {
	t.Parallel()

	t.Run("neither_id_nor_url", func(t *testing.T) {
		t.Parallel()

		_, _, err := New(nil, nil).TestProxy(t.Context(), nil, TestProxyInput{})

		var te *mcpserver.ToolError
		require.ErrorAs(t, err, &te)
		assert.Equal(t, mcpserver.ErrCodeValidation, te.Code)
	})

	t.Run("by_saved_id_ok", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		svc := buildProxiesServiceMock(ctrl, func(m *MockproxiesService) {
			m.EXPECT().Get(gomock.Any(), int64(3)).Return(entity.OutboundProxy{
				ID:  3,
				URL: "socks5://u:topsecret@127.0.0.1:1080",
			}, nil)
			m.EXPECT().Test(gomock.Any(), "socks5://u:topsecret@127.0.0.1:1080").Return(17*time.Millisecond, nil)
		})

		_, out, err := New(svc, nil).TestProxy(t.Context(), nil, TestProxyInput{ID: utils.Ptr(int64(3))})
		require.NoError(t, err)
		assert.True(t, out.OK)
		assert.Equal(t, "socks5://u:•••••@127.0.0.1:1080", out.RedactedURL)
		require.NotNil(t, out.LatencyMS)
		assert.Equal(t, int64(17), *out.LatencyMS)
	})

	t.Run("by_url_with_separate_creds_unreachable", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		svc := buildProxiesServiceMock(ctrl, func(m *MockproxiesService) {
			m.EXPECT().Test(gomock.Any(), "http://u:pw@127.0.0.1:1").Return(time.Duration(0), errors.New("connection refused"))
		})

		_, out, err := New(svc, nil).TestProxy(t.Context(), nil, TestProxyInput{
			URL:      utils.Ptr("http://127.0.0.1:1"),
			Username: "u",
			Password: "pw",
		})
		require.NoError(t, err)
		assert.False(t, out.OK)
		assert.Equal(t, "http://u:•••••@127.0.0.1:1", out.RedactedURL)
		assert.Equal(t, "connection refused", out.Error)
	})
}
