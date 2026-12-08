package nodes

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/postlog/subgen/internal/entity"
)

var ctx = context.Background()

// validNode is a node that passes validateNode: one inbound "force" :8443 (id 10). Its
// base path already starts with "/", so validateNode does not mutate it — the value the
// service forwards to the repo equals validNode() (mocks assert that exact node).
func validNode() entity.Node {
	return entity.Node{
		Name: "RU1", VPNHost: "1.2.3.4", PanelBaseURL: "https://1.2.3.4:2096", PanelBasePath: "/p/",
		Inbounds: []entity.Inbound{{ID: 10, Name: "force", Port: 8443, Kind: entity.InboundKindVLESS, VLESS: &entity.VLESSSettings{StreamInfo: entity.StreamInfo{Network: "tcp", Security: "none"}}}},
	}
}

// updateNode is validNode with an id set — an update rather than a create. Token is empty,
// so the service calls Update with setToken=false.
func updateNode() entity.Node { n := validNode(); n.ID = 7; return n }

func TestService_Save(t *testing.T) {
	targetErr := errors.New("store")

	importNode := func() entity.Node { n := validNode(); n.Inbounds[0].VLESS = nil; return n }
	target := entity.PanelTarget{BaseURL: validNode().PanelBaseURL, BasePath: validNode().PanelBasePath}
	panelRow := entity.PanelInbound{Port: 8443, Protocol: "vless", Stream: entity.StreamInfo{Network: "tcp", Security: "none"}}

	tt := []struct {
		name                  string
		node                  entity.Node
		buildNodesRepoMock    func(m *MocknodesRepo)
		buildPanelServiceMock func(*MockpanelService)
		wantID                int64
		err                   error // sentinel/target to ErrorIs; nil => success
	}{
		{
			name: "error.unsupported_before_create", node: validNode(), err: entity.ErrUnsupportedPanelVersion,
			buildPanelServiceMock: func(m *MockpanelService) {
				m.EXPECT().CheckCompatibility(gomock.Any(), target).Return(entity.ErrUnsupportedPanelVersion)
			},
		},
		{
			name: "success.default_import", node: importNode(), wantID: 5,
			buildPanelServiceMock: func(m *MockpanelService) {
				m.EXPECT().CheckCompatibility(gomock.Any(), target).Return(nil)

				m.EXPECT().ListInbounds(gomock.Any(), target).Return([]entity.PanelInbound{panelRow}, nil)
			},
			buildNodesRepoMock: func(m *MocknodesRepo) { m.EXPECT().Create(gomock.Any(), validNode()).Return(int64(5), nil) },
		},
		{
			name: "error.panel_timeout", node: importNode(), err: entity.ErrVLESSImport,
			buildPanelServiceMock: func(m *MockpanelService) {
				m.EXPECT().CheckCompatibility(gomock.Any(), target).Return(nil)

				m.EXPECT().ListInbounds(gomock.Any(), target).Return(nil, context.DeadlineExceeded)
			},
		},
		{
			name: "error.missing_port", node: importNode(), err: entity.ErrVLESSInbound,
			buildPanelServiceMock: func(m *MockpanelService) {
				m.EXPECT().CheckCompatibility(gomock.Any(), target).Return(nil)
				m.EXPECT().ListInbounds(gomock.Any(), target).Return(nil, nil)
			},
		},
		{
			name: "error.ambiguous_flow", node: importNode(), err: entity.ErrVLESSFlow,
			buildPanelServiceMock: func(m *MockpanelService) {
				m.EXPECT().CheckCompatibility(gomock.Any(), target).Return(nil)

				r := panelRow
				r.Clients = []entity.PanelClient{{Flow: "xtls-rprx-vision"}, {}}
				m.EXPECT().ListInbounds(gomock.Any(), target).Return([]entity.PanelInbound{r}, nil)
			},
		},

		{
			name: "error.invalid_node", node: func() entity.Node { n := validNode(); n.Name = "bad.name"; return n }(),
			err: entity.ErrValidationNodeName, // no repo calls
		},
		{
			name: "success.create", node: validNode(), wantID: 5,
			buildPanelServiceMock: func(m *MockpanelService) { m.EXPECT().CheckCompatibility(gomock.Any(), target).Return(nil) },
			buildNodesRepoMock: func(m *MocknodesRepo) {
				m.EXPECT().Create(gomock.Any(), validNode()).Return(int64(5), nil)
			},
		},
		{
			name: "error.create_conflict", node: validNode(),
			err:                   entity.ErrNodeNameTaken,
			buildPanelServiceMock: func(m *MockpanelService) { m.EXPECT().CheckCompatibility(gomock.Any(), target).Return(nil) },
			buildNodesRepoMock: func(m *MocknodesRepo) {
				m.EXPECT().Create(gomock.Any(), validNode()).Return(int64(0), entity.ErrNodeNameTaken)
			},
		},
		{
			name: "success.update", node: updateNode(), wantID: 7,
			buildNodesRepoMock: func(m *MocknodesRepo) {
				prev := updateNode()
				prev.Token = "stored-tok"
				m.EXPECT().Get(gomock.Any(), int64(7)).Return(&prev, nil)
				m.EXPECT().Update(gomock.Any(), int64(7), updateNode(), false).Return(nil)
			},
		},
		{
			name: "error.update_url_changed_without_token",
			node: func() entity.Node {
				n := updateNode()
				n.PanelBaseURL = "https://attacker.example:2096"

				return n
			}(),
			err: entity.ErrValidationPanelTokenRequired,
			buildNodesRepoMock: func(m *MocknodesRepo) {
				prev := updateNode()
				prev.Token = "stored-tok"
				m.EXPECT().Get(gomock.Any(), int64(7)).Return(&prev, nil)
			},
		},
		{
			name: "error.update_path_changed_without_token",
			node: func() entity.Node {
				n := updateNode()
				n.PanelBasePath = "/other/"

				return n
			}(),
			err: entity.ErrValidationPanelTokenRequired,
			buildNodesRepoMock: func(m *MocknodesRepo) {
				prev := updateNode()
				prev.Token = "stored-tok"
				m.EXPECT().Get(gomock.Any(), int64(7)).Return(&prev, nil)
			},
		},
		{
			name: "success.update_url_changed_with_new_token",
			node: func() entity.Node {
				n := updateNode()
				n.PanelBaseURL = "https://new-panel.example:2096"
				n.Token = "fresh-token"

				return n
			}(),
			wantID: 7,
			buildNodesRepoMock: func(m *MocknodesRepo) {
				n := updateNode()
				n.PanelBaseURL = "https://new-panel.example:2096"
				n.Token = "fresh-token"
				m.EXPECT().Update(gomock.Any(), int64(7), n, true).Return(nil)
			},
		},
		{
			name: "error.update_referenced", node: updateNode(),
			err: entity.ErrInboundReferenced, // FK refused a dropped inbound — propagated
			buildNodesRepoMock: func(m *MocknodesRepo) {
				prev := updateNode()
				prev.Token = "stored-tok"
				m.EXPECT().Get(gomock.Any(), int64(7)).Return(&prev, nil)
				m.EXPECT().Update(gomock.Any(), int64(7), updateNode(), false).Return(entity.ErrInboundReferenced)
			},
		},
		{
			name: "error.update_repo", node: updateNode(),
			err: targetErr,
			buildNodesRepoMock: func(m *MocknodesRepo) {
				prev := updateNode()
				prev.Token = "stored-tok"
				m.EXPECT().Get(gomock.Any(), int64(7)).Return(&prev, nil)
				m.EXPECT().Update(gomock.Any(), int64(7), updateNode(), false).Return(targetErr)
			},
		},
	}

	t.Parallel()

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)

			m := NewMocknodesRepo(ctrl)
			if tc.buildNodesRepoMock != nil {
				tc.buildNodesRepoMock(m)
			}

			client := NewMockpanelService(ctrl)
			if tc.buildPanelServiceMock != nil {
				tc.buildPanelServiceMock(client)
			}

			fleet := NewMockfleetService(ctrl)
			if tc.err == nil {
				fleet.EXPECT().InvalidateObservations()
			}

			id, err := New(m, client, fleet, nil).Save(ctx, tc.node)

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.wantID, id)
		})
	}
}

func TestService_Delete(t *testing.T) {
	targetErr := errors.New("store")

	tt := []struct {
		name               string
		buildNodesRepoMock func(m *MocknodesRepo)
		err                error
	}{
		{
			name: "success",
			buildNodesRepoMock: func(m *MocknodesRepo) {
				m.EXPECT().Delete(gomock.Any(), int64(7)).Return(nil)
			},
		},
		{
			name: "error.not_found",
			err:  entity.ErrNodeNotFound, // repo found no row to delete — propagated
			buildNodesRepoMock: func(m *MocknodesRepo) {
				m.EXPECT().Delete(gomock.Any(), int64(7)).Return(entity.ErrNodeNotFound)
			},
		},
		{
			name: "error.referenced",
			err:  entity.ErrInboundReferenced, // FK refused a referenced inbound — propagated
			buildNodesRepoMock: func(m *MocknodesRepo) {
				m.EXPECT().Delete(gomock.Any(), int64(7)).Return(entity.ErrInboundReferenced)
			},
		},
		{
			name: "error.repo",
			err:  targetErr,
			buildNodesRepoMock: func(m *MocknodesRepo) {
				m.EXPECT().Delete(gomock.Any(), int64(7)).Return(targetErr)
			},
		},
	}

	t.Parallel()

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)

			m := NewMocknodesRepo(ctrl)
			if tc.buildNodesRepoMock != nil {
				tc.buildNodesRepoMock(m)
			}

			fleet := NewMockfleetService(ctrl)
			if tc.err == nil {
				fleet.EXPECT().InvalidateObservations()
			}

			err := New(m, nil, fleet, nil).Delete(ctx, 7)

			require.ErrorIs(t, err, tc.err)
		})
	}
}

func TestService_ImportVLESS(t *testing.T) {
	t.Parallel()

	panelRow := entity.PanelInbound{
		Port:     8443,
		Protocol: entity.InboundKindVLESS,
		Stream:   entity.StreamInfo{Network: "tcp", Security: "none"},
	}

	stored := &entity.Node{
		ID:            7,
		Name:          "RU1",
		PanelBaseURL:  "https://1.2.3.4:2096",
		PanelBasePath: "/p/",
		Token:         "secret-3xui-token",
	}

	tt := []struct {
		name                  string
		req                   entity.VLESSImportRequest
		buildNodesRepoMock    func(m *MocknodesRepo)
		buildPanelServiceMock func(m *MockpanelService)
		wantErr               error
	}{
		{
			name: "error.redirect_stored_token_url_mismatch",
			req: entity.VLESSImportRequest{
				NodeID:        7,
				PanelBaseURL:  "https://attacker.example:2096",
				PanelBasePath: "/p/",
				Port:          8443,
			},
			buildNodesRepoMock: func(m *MocknodesRepo) {
				m.EXPECT().Get(gomock.Any(), int64(7)).Return(stored, nil)
			},
			wantErr: entity.ErrValidationPanelTokenRequired,
		},
		{
			name: "error.redirect_stored_token_path_mismatch",
			req: entity.VLESSImportRequest{
				NodeID:        7,
				PanelBaseURL:  "https://1.2.3.4:2096",
				PanelBasePath: "/evil/",
				Port:          8443,
			},
			buildNodesRepoMock: func(m *MocknodesRepo) {
				m.EXPECT().Get(gomock.Any(), int64(7)).Return(stored, nil)
			},
			wantErr: entity.ErrValidationPanelTokenRequired,
		},
		{
			name: "error.invalid_base_path_query",
			req: entity.VLESSImportRequest{
				PanelBaseURL:  "https://1.2.3.4:2096",
				PanelBasePath: "/p?leak=1",
				Token:         "tok",
				Port:          8443,
			},
			wantErr: entity.ErrValidationBasePath,
		},
		{
			name: "success.by_node_id_omitting_url",
			req: entity.VLESSImportRequest{
				NodeID: 7,
				Port:   8443,
			},
			buildNodesRepoMock: func(m *MocknodesRepo) {
				m.EXPECT().Get(gomock.Any(), int64(7)).Return(stored, nil)
			},
			buildPanelServiceMock: func(m *MockpanelService) {
				m.EXPECT().ListInbounds(gomock.Any(), entity.PanelTarget{
					BaseURL:  "https://1.2.3.4:2096",
					BasePath: "/p/",
					Token:    "secret-3xui-token",
				}).Return([]entity.PanelInbound{panelRow}, nil)
			},
		},
	}

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ctrl := gomock.NewController(t)

			nodesMock := NewMocknodesRepo(ctrl)
			if tc.buildNodesRepoMock != nil {
				tc.buildNodesRepoMock(nodesMock)
			}

			panelMock := NewMockpanelService(ctrl)
			if tc.buildPanelServiceMock != nil {
				tc.buildPanelServiceMock(panelMock)
			}

			vless, _, err := New(nodesMock, panelMock, nil, nil).ImportVLESS(t.Context(), tc.req)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, vless)
			assert.Equal(t, "tcp", vless.Network)
		})
	}
}
