package nodes_get

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/oas"
)

func TestHandler_NodesGet(t *testing.T) {
	internalErr := errors.New("db down")

	tt := []struct {
		name string

		buildNodesMock func(m *MocknodesRepo)

		result oas.NodesGetRes
		err    error
	}{
		{
			name: "success",
			buildNodesMock: func(m *MocknodesRepo) {
				m.EXPECT().List(gomock.Any()).Return([]entity.Node{{
					ID:            1,
					Name:          "RU1",
					VPNHost:       "vpn.example",
					PanelBaseURL:  "https://panel.example",
					PanelBasePath: "/app",
					Inbounds: []entity.Inbound{
						{ID: 10, Name: "smart", Port: 8443, Kind: entity.InboundKindVLESS},
						{ID: 11, Name: "force", Port: 9443, Kind: entity.InboundKindVLESS},
						{
							ID: 12, Name: "hy2", Port: 443, Kind: entity.InboundKindHysteria2,
							Hysteria2: &entity.Hysteria2Settings{
								Password:     "hy2-pass",
								Obfs:         "salamander",
								ObfsPassword: "obfs-pass",
								SNI:          "sni.example",
								Up:           "50 Mbps",
								Down:         "100 Mbps",
							},
						},
					},
				}}, nil)
			},
			result: &oas.NodesGetOK{Nodes: []oas.NodesGetOKNodesItem{{
				ID:            1,
				Name:          "RU1",
				VpnHost:       "vpn.example",
				PanelBaseURL:  "https://panel.example",
				PanelBasePath: "/app",
				Inbounds: []oas.NodesGetOKNodesItemInboundsItem{
					{ID: 11, Name: "force", Port: 9443, UDP: oas.NewOptBool(true), Kind: oas.NewOptString(entity.InboundKindVLESS)},
					{
						ID: 12, Name: "hy2", Port: 443, UDP: oas.NewOptBool(true), Kind: oas.NewOptString(entity.InboundKindHysteria2),
						Hysteria2: oas.NewOptNodesGetOKNodesItemInboundsItemHysteria2(oas.NodesGetOKNodesItemInboundsItemHysteria2{
							Password:     oas.NewOptString("hy2-pass"),
							Obfs:         oas.NewOptString("salamander"),
							ObfsPassword: oas.NewOptString("obfs-pass"),
							Sni:          oas.NewOptString("sni.example"),
							Up:           oas.NewOptString("50 Mbps"),
							Down:         oas.NewOptString("100 Mbps"),
						}),
					},
					{ID: 10, Name: "smart", Port: 8443, UDP: oas.NewOptBool(true), Kind: oas.NewOptString(entity.InboundKindVLESS)},
				},
			}}},
		},
		{
			name: "empty",
			buildNodesMock: func(m *MocknodesRepo) {
				m.EXPECT().List(gomock.Any()).Return([]entity.Node{}, nil)
			},
			result: &oas.NodesGetOK{Nodes: []oas.NodesGetOKNodesItem{}},
		},
		{
			name: "error.list",
			buildNodesMock: func(m *MocknodesRepo) {
				m.EXPECT().List(gomock.Any()).Return(nil, internalErr)
			},
			err: internalErr,
		},
	}

	t.Parallel()

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)

			nodes := NewMocknodesRepo(ctrl)
			if tc.buildNodesMock != nil {
				tc.buildNodesMock(nodes)
			}

			res, err := New(nodes).NodesGet(context.Background())

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.result, res)
		})
	}
}
