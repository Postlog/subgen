package nodes

import (
	"database/sql"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/postlog/subgen/internal/entity"
	mcpserver "github.com/postlog/subgen/internal/mcp/server"
	"github.com/postlog/subgen/internal/utils"
)

func buildNodesRepoMock(ctrl *gomock.Controller, setup func(m *MocknodesRepo)) *MocknodesRepo {
	m := NewMocknodesRepo(ctrl)
	if setup != nil {
		setup(m)
	}

	return m
}

func buildNodesServiceMock(ctrl *gomock.Controller, setup func(m *MocknodesService)) *MocknodesService {
	m := NewMocknodesService(ctrl)
	if setup != nil {
		setup(m)
	}

	return m
}

func buildPanelServiceMock(ctrl *gomock.Controller, setup func(m *MockpanelService)) *MockpanelService {
	m := NewMockpanelService(ctrl)
	if setup != nil {
		setup(m)
	}

	return m
}

func sampleNode() entity.Node {
	return entity.Node{
		ID:            1,
		Name:          "RU1",
		VPNHost:       "ru1.example",
		PanelBaseURL:  "https://ru1.example:2053",
		PanelBasePath: "/secret/",
		Token:         "super-secret-3xui-token",
		ProxyIDs:      []int64{3, 7},
		Inbounds: []entity.Inbound{
			{
				ID:         10,
				Name:       "vless-main",
				Port:       443,
				PublicPort: 8443,
				Kind:       entity.InboundKindVLESS,
				UDP:        utils.Ptr(true),
				VLESS: &entity.VLESSSettings{
					Flow:       "xtls-rprx-vision",
					StreamInfo: entity.StreamInfo{Network: "tcp", Security: "reality", PublicKey: "pk", ServerName: "example.com"},
				},
				Options: []entity.ProxyOption{{Key: "packet-encoding", Type: entity.ProxyOptionString, Value: "xudp"}},
			},
			{
				ID:   11,
				Name: "hy2-main",
				Port: 443,
				Kind: entity.InboundKindHysteria2,
				UDP:  utils.Ptr(true),
				Hysteria2: &entity.Hysteria2Settings{
					Password:     "hy2-client-pass",
					Obfs:         "salamander",
					ObfsPassword: "hy2-obfs-pass",
					Up:           "50 Mbps",
					Down:         "100 Mbps",
				},
			},
		},
	}
}

func TestTools_ListNodes(t *testing.T) {
	t.Parallel()

	ctrl := gomock.NewController(t)
	repo := buildNodesRepoMock(ctrl, func(m *MocknodesRepo) {
		m.EXPECT().List(gomock.Any()).Return([]entity.Node{sampleNode()}, nil)
	})

	_, out, err := New(repo, nil, nil).ListNodes(t.Context(), nil, ListNodesInput{})
	require.NoError(t, err)
	require.Len(t, out.Nodes, 1)
	assert.Equal(t, "/secret/", out.Nodes[0].PanelBasePath)
	assert.Equal(t, []int64{3, 7}, out.Nodes[0].ProxyIDs)
	require.Len(t, out.Nodes[0].Inbounds, 2)
	assert.Equal(t, "hy2-main", out.Nodes[0].Inbounds[0].Name)
	assert.Equal(t, 0, out.Nodes[0].Inbounds[0].PublicPort)
	assert.Equal(t, 443, out.Nodes[0].Inbounds[1].Port)
	assert.Equal(t, 8443, out.Nodes[0].Inbounds[1].PublicPort)
	require.NotNil(t, out.Nodes[0].Inbounds[0].Hysteria2)
	assert.Equal(t, "hy2-client-pass", out.Nodes[0].Inbounds[0].Hysteria2.Password)
	assert.Equal(t, "hy2-obfs-pass", out.Nodes[0].Inbounds[0].Hysteria2.ObfsPassword)
}

func TestTools_GetNode(t *testing.T) {
	t.Parallel()

	t.Run("by_id_includes_user_counts", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		n := sampleNode()
		repo := buildNodesRepoMock(ctrl, func(m *MocknodesRepo) {
			m.EXPECT().Get(gomock.Any(), int64(1)).Return(&n, nil)
			m.EXPECT().InboundUserCounts(gomock.Any(), int64(1)).Return(map[int64]int{10: 3, 11: 1}, nil)
		})

		_, out, err := New(repo, nil, nil).GetNode(t.Context(), nil, GetNodeInput{ID: utils.Ptr(int64(1))})
		require.NoError(t, err)
		require.Len(t, out.Node.Inbounds, 2)
		assert.Equal(t, 1, *out.Node.Inbounds[0].UserCount) // hy2-main (11)
		assert.Equal(t, 3, *out.Node.Inbounds[1].UserCount) // vless-main (10)
	})

	t.Run("validation_neither_id_nor_name", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		_, _, err := New(buildNodesRepoMock(ctrl, nil), nil, nil).GetNode(t.Context(), nil, GetNodeInput{})

		var te *mcpserver.ToolError
		require.ErrorAs(t, err, &te)
		assert.Equal(t, mcpserver.ErrCodeValidation, te.Code)
	})

	t.Run("not_found", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		repo := buildNodesRepoMock(ctrl, func(m *MocknodesRepo) {
			m.EXPECT().Get(gomock.Any(), int64(99)).Return(nil, sql.ErrNoRows)
		})

		_, _, err := New(repo, nil, nil).GetNode(t.Context(), nil, GetNodeInput{ID: utils.Ptr(int64(99))})

		var te *mcpserver.ToolError
		require.ErrorAs(t, err, &te)
		assert.Equal(t, mcpserver.ErrCodeNotFound, te.Code)
	})
}

func TestTools_SaveNode_And_DeleteNode(t *testing.T) {
	t.Parallel()

	t.Run("save_node_create", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		n := sampleNode()
		svc := buildNodesServiceMock(ctrl, func(m *MocknodesService) {
			m.EXPECT().Save(gomock.Any(), gomock.Any()).DoAndReturn(func(_ any, got entity.Node) (int64, error) {
				require.Len(t, got.Inbounds, 1)
				assert.Equal(t, 24446, got.Inbounds[0].Port)
				assert.Equal(t, 443, got.Inbounds[0].PublicPort)

				return 1, nil
			})
		})
		repo := buildNodesRepoMock(ctrl, func(m *MocknodesRepo) {
			m.EXPECT().Get(gomock.Any(), int64(1)).Return(&n, nil)
		})

		_, out, err := New(repo, svc, nil).SaveNode(t.Context(), nil, SaveNodeInput{
			Name:          "RU1",
			VPNHost:       "ru1.example",
			PanelBaseURL:  "https://ru1.example:2053",
			PanelBasePath: "/secret/",
			Token:         "tok",
			Inbounds:      []SaveInboundInput{{Name: "vless-main", Port: 24446, PublicPort: 443}},
		})
		require.NoError(t, err)
		assert.True(t, out.Created)
		assert.Equal(t, int64(1), out.Node.ID)
		assert.Equal(t, 8443, out.Node.Inbounds[1].PublicPort)
	})

	t.Run("save_node_public_port_invalid_maps_to_validation", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		svc := buildNodesServiceMock(ctrl, func(m *MocknodesService) {
			m.EXPECT().Save(gomock.Any(), gomock.Any()).Return(int64(0), entity.ErrValidationPublicPort)
		})

		_, _, err := New(nil, svc, nil).SaveNode(t.Context(), nil, SaveNodeInput{
			Name:     "RU1",
			Inbounds: []SaveInboundInput{{Name: "vless-main", Port: 24446, PublicPort: 70000}},
		})

		var te *mcpserver.ToolError
		require.ErrorAs(t, err, &te)
		assert.Equal(t, mcpserver.ErrCodeValidation, te.Code)
	})

	t.Run("save_node_token_required_maps_to_validation", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		svc := buildNodesServiceMock(ctrl, func(m *MocknodesService) {
			m.EXPECT().Save(gomock.Any(), gomock.Any()).Return(int64(0), entity.ErrValidationPanelTokenRequired)
		})

		_, _, err := New(nil, svc, nil).SaveNode(t.Context(), nil, SaveNodeInput{ID: 1})

		var te *mcpserver.ToolError
		require.ErrorAs(t, err, &te)
		assert.Equal(t, mcpserver.ErrCodeValidation, te.Code)
	})

	t.Run("delete_node_referenced", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		svc := buildNodesServiceMock(ctrl, func(m *MocknodesService) {
			m.EXPECT().Delete(gomock.Any(), int64(1)).Return(entity.ErrInboundReferenced)
		})

		_, _, err := New(nil, svc, nil).DeleteNode(t.Context(), nil, DeleteNodeInput{ID: 1})

		var te *mcpserver.ToolError
		require.ErrorAs(t, err, &te)
		assert.Equal(t, mcpserver.ErrCodeReferenced, te.Code)
	})
}

func TestTools_ImportNodeVLESS(t *testing.T) {
	t.Parallel()

	ctrl := gomock.NewController(t)
	svc := buildNodesServiceMock(ctrl, func(m *MocknodesService) {
		m.EXPECT().ImportVLESS(gomock.Any(), gomock.Any()).Return(
			&entity.VLESSSettings{StreamInfo: entity.StreamInfo{Network: "tcp", Security: "none"}},
			[]entity.ProxyOption{{Key: "packet-encoding", Type: entity.ProxyOptionString, Value: "xudp"}},
			nil,
		)
	})

	_, out, err := New(nil, svc, nil).ImportNodeVLESS(t.Context(), nil, ImportNodeVLESSInput{NodeID: 1, Port: 443})
	require.NoError(t, err)
	assert.Equal(t, "tcp", out.VLESS.Network)
	require.Len(t, out.Options, 1)
	assert.Equal(t, "packet-encoding", out.Options[0].Key)
}

func TestTools_ProbeNode(t *testing.T) {
	t.Parallel()

	t.Run("compatible_with_shared_port_and_drift", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		n := sampleNode()
		n.ProxyURLs = []string{"socks5://172.18.0.1:10898"}
		n.Inbounds = append(n.Inbounds, entity.Inbound{ID: 12, Name: "vless-missing", Port: 8443, Kind: entity.InboundKindVLESS})

		wantTarget := n.PanelTarget()
		repo := buildNodesRepoMock(ctrl, func(m *MocknodesRepo) {
			m.EXPECT().Get(gomock.Any(), int64(1)).Return(&n, nil)
		})
		panel := buildPanelServiceMock(ctrl, func(m *MockpanelService) {
			m.EXPECT().CheckVersion(gomock.Any(), wantTarget).Return("3.2.4", true, nil)
			m.EXPECT().ListInbounds(gomock.Any(), wantTarget).Return([]entity.PanelInbound{
				{
					ID:       101,
					Port:     443,
					Protocol: entity.InboundKindVLESS,
					Remark:   "in-443-tcp",
					Enable:   true,
					Clients:  []entity.PanelClient{{Email: "alice"}},
					Stream:   entity.StreamInfo{Network: "raw", Security: "none"},
				},
			}, nil)
		})

		_, out, err := New(repo, nil, panel).ProbeNode(t.Context(), nil, ProbeNodeInput{ID: 1})
		require.NoError(t, err)
		assert.True(t, out.Reachable)
		assert.True(t, out.Compatible)
		assert.Equal(t, "3.2.4", out.PanelVersion)
		require.Len(t, out.PanelInbounds, 1)
		// Both registered inbounds on port 443 (VLESS + Hysteria2) are reported.
		assert.Len(t, out.PanelInbounds[0].RegisteredInbounds, 2)
		assert.Equal(t, "tcp", out.PanelInbounds[0].VLESS.Network)
		// Unmatched VLESS inbound on port 8443 is surfaced as drift.
		require.Len(t, out.UnmatchedRegisteredVLESSInbounds, 1)
		assert.Equal(t, "vless-missing", out.UnmatchedRegisteredVLESSInbounds[0].Name)
	})

	t.Run("panel_unreachable_returns_structured_output", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		n := sampleNode()
		repo := buildNodesRepoMock(ctrl, func(m *MocknodesRepo) {
			m.EXPECT().Get(gomock.Any(), int64(1)).Return(&n, nil)
		})
		panel := buildPanelServiceMock(ctrl, func(m *MockpanelService) {
			m.EXPECT().CheckVersion(gomock.Any(), gomock.Any()).Return("", false, errors.New("connection refused"))
		})

		_, out, err := New(repo, nil, panel).ProbeNode(t.Context(), nil, ProbeNodeInput{ID: 1})
		require.NoError(t, err)
		assert.False(t, out.Reachable)
		assert.NotEmpty(t, out.Error)
	})
}
