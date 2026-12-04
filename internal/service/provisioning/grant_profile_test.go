package provisioning

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/postlog/subgen/internal/entity"
)

func TestService_GrantProfileInbound(t *testing.T) {
	t.Parallel()

	broken := errors.New("panel unavailable")
	hy := entity.GrantTarget{Inbound: entity.Inbound{ID: 14, Kind: entity.InboundKindHysteria2}}
	vl := entity.GrantTarget{Inbound: entity.Inbound{ID: 14, Port: 443, Kind: entity.InboundKindVLESS}}
	alice := entity.GrantRecipient{ID: 3, Name: "alice", SubID: "s"}
	panelIdentity := entity.PanelClient{Email: "alice", SubID: "s", UUID: fixedClientID}
	recipients := func(m *MockusersRepo) {
		m.EXPECT().GrantRecipients(gomock.Any(), entity.ConfigKindMihomo, vl, int64(0), 33).Return([]entity.GrantRecipient{alice}, nil)
	}
	options := func(m *MockpanelClient) {
		m.EXPECT().InboundOptions(gomock.Any(), vl.Panel).Return([]entity.PanelInbound{{Port: 443, ID: 8, Protocol: "vless"}}, nil)
	}

	tt := []struct {
		name           string
		target         entity.GrantTarget
		buildUsersMock func(*MockusersRepo)
		buildPanelMock func(*MockpanelClient)
		result         entity.GrantBatch
		err            error
	}{
		{name: "empty.audience", target: vl, buildUsersMock: func(m *MockusersRepo) {
			m.EXPECT().GrantRecipients(gomock.Any(), entity.ConfigKindMihomo, vl, int64(0), 33).Return(nil, nil)
		}},
		{name: "success.static", target: hy, buildUsersMock: func(m *MockusersRepo) {
			m.EXPECT().GrantHysteria(gomock.Any(), entity.ConfigKindMihomo, int64(14)).Return(int64(8000), nil)
		}, result: entity.GrantBatch{Granted: 8000}},
		{name: "success.recover_unacknowledged_panel_write", target: vl, buildUsersMock: func(m *MockusersRepo) {
			recipients(m)
			m.EXPECT().AcknowledgeGrants(gomock.Any(), int64(14), "", []entity.GrantCredential{{UserID: 3, UUID: fixedClientID}}).Return(nil)
		}, buildPanelMock: func(m *MockpanelClient) {
			options(m)
			m.EXPECT().ClientBinding(gomock.Any(), vl.Panel, "alice").Return(panelIdentity, []int{8}, nil)
		}, result: entity.GrantBatch{Granted: 1}},
		{name: "error.foreign_identity", target: vl, buildUsersMock: func(m *MockusersRepo) {
			recipients(m)
			m.EXPECT().AcknowledgeGrants(gomock.Any(), int64(14), "", gomock.Nil()).Return(nil)
		}, buildPanelMock: func(m *MockpanelClient) {
			options(m)
			m.EXPECT().ClientBinding(gomock.Any(), vl.Panel, "alice").Return(entity.PanelClient{Email: "alice", SubID: "foreign", UUID: uuid.New()}, []int{8}, nil)
		}, result: entity.GrantBatch{Failed: []string{"alice"}}},
		{name: "error.lookup", target: vl, buildUsersMock: recipients, buildPanelMock: func(m *MockpanelClient) {
			options(m)
			m.EXPECT().ClientBinding(gomock.Any(), vl.Panel, "alice").Return(entity.PanelClient{}, nil, broken)
		}, err: broken},
	}
	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)
			nodes := NewMocknodesRepo(ctrl)
			nodes.EXPECT().GrantTarget(gomock.Any(), int64(14)).Return(tc.target, nil)

			users := NewMockusersRepo(ctrl)
			if tc.buildUsersMock != nil {
				tc.buildUsersMock(users)
			}

			panel := NewMockpanelClient(ctrl)
			if tc.buildPanelMock != nil {
				tc.buildPanelMock(panel)
			}

			got, err := New(users, nodes, panel).GrantProfileInbound(context.Background(), 14, 0)
			require.ErrorIs(t, err, tc.err)
			require.Equal(t, tc.result, got)
		})
	}
}
