package users

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/postlog/subgen/internal/entity"
)

func TestUseCase_GrantProfileInbound(t *testing.T) {
	t.Parallel()

	broken := errors.New("panel unavailable")
	hy := entity.GrantTarget{Inbound: entity.Inbound{ID: 14, Kind: entity.InboundKindHysteria2}}
	vl := entity.GrantTarget{Inbound: entity.Inbound{ID: 14, Port: 443, Kind: entity.InboundKindVLESS}}
	alice := entity.GrantRecipient{ID: 3, Name: "alice", SubID: "s"}
	bob := entity.GrantRecipient{ID: 4, Name: "bob", SubID: "sub-b", OnPanel: true}
	panelIdentity := entity.PanelClient{Email: "alice", SubID: "s", UUID: fixedClientID}
	recipients := func(m *MockusersRepo) {
		m.EXPECT().GrantRecipients(gomock.Any(), entity.ConfigKindMihomo, vl, int64(0), 33).Return([]entity.GrantRecipient{alice}, nil)
	}
	options := func(m *MockpanelService) {
		m.EXPECT().InboundOptions(gomock.Any(), vl.Panel).Return([]entity.PanelInbound{{Port: 443, ID: 8, Protocol: "vless"}}, nil)
	}

	tt := []struct {
		name           string
		target         entity.GrantTarget
		buildUsersMock func(*MockusersRepo)
		buildPanelMock func(*MockpanelService)
		invalidates    bool
		result         entity.GrantBatch
		err            error
	}{
		{name: "empty.audience", target: vl, buildUsersMock: func(m *MockusersRepo) {
			m.EXPECT().GrantRecipients(gomock.Any(), entity.ConfigKindMihomo, vl, int64(0), 33).Return(nil, nil)
		}},
		{name: "success.static", target: hy, buildUsersMock: func(m *MockusersRepo) {
			m.EXPECT().GrantHysteria(gomock.Any(), entity.ConfigKindMihomo, int64(14)).Return(int64(8000), nil)
		}, result: entity.GrantBatch{Granted: 8000}},
		{name: "success.recover_unacknowledged_panel_write", target: vl, invalidates: true, buildUsersMock: func(m *MockusersRepo) {
			recipients(m)
			m.EXPECT().AcknowledgeGrants(gomock.Any(), int64(14), "", []entity.GrantCredential{{UserID: 3, UUID: fixedClientID}}).Return(nil)
		}, buildPanelMock: func(m *MockpanelService) {
			options(m)
			m.EXPECT().ClientBinding(gomock.Any(), vl.Panel, "alice").Return(panelIdentity, []int{8}, nil)
		}, result: entity.GrantBatch{Granted: 1}},
		{name: "error.incompatible_reported_flow", target: vl, buildUsersMock: func(m *MockusersRepo) {
			recipients(m)
			m.EXPECT().AcknowledgeGrants(gomock.Any(), int64(14), "", gomock.Nil()).Return(nil)
		}, buildPanelMock: func(m *MockpanelService) {
			options(m)

			client := panelIdentity
			client.Flow = "xtls-rprx-vision"
			m.EXPECT().ClientBinding(gomock.Any(), vl.Panel, "alice").Return(client, []int{1}, nil)
		}, result: entity.GrantBatch{Failed: []string{"alice"}}},
		{name: "error.foreign_identity", target: vl, buildUsersMock: func(m *MockusersRepo) {
			recipients(m)
			m.EXPECT().AcknowledgeGrants(gomock.Any(), int64(14), "", gomock.Nil()).Return(nil)
		}, buildPanelMock: func(m *MockpanelService) {
			options(m)
			m.EXPECT().ClientBinding(gomock.Any(), vl.Panel, "alice").Return(entity.PanelClient{Email: "alice", SubID: "foreign", UUID: uuid.New()}, []int{8}, nil)
		}, result: entity.GrantBatch{Failed: []string{"alice"}}},
		{
			name: "error.attach_after_create", target: vl, invalidates: true,
			buildUsersMock: func(m *MockusersRepo) {
				m.EXPECT().GrantRecipients(gomock.Any(), entity.ConfigKindMihomo, vl, int64(0), 33).Return([]entity.GrantRecipient{alice, bob}, nil)
				m.EXPECT().AcknowledgeGrants(gomock.Any(), int64(14), "", []entity.GrantCredential{{UserID: alice.ID, UUID: fixedClientID}}).Return(nil)
			},
			buildPanelMock: func(m *MockpanelService) {
				options(m)
				m.EXPECT().ClientBinding(gomock.Any(), vl.Panel, "alice").Return(entity.PanelClient{}, nil, entity.ErrPanelClientNotFound)
				m.EXPECT().ClientBinding(gomock.Any(), vl.Panel, "bob").Return(entity.PanelClient{Email: "bob", SubID: "sub-b", UUID: uuid.New()}, []int{1}, nil)
				m.EXPECT().CreateClients(gomock.Any(), vl.Panel, []entity.ClientSpec{{ID: fixedClientID, Email: "alice", SubID: "s"}}, 8).Return([]string{"alice"}, nil)
				m.EXPECT().AttachClients(gomock.Any(), vl.Panel, []string{"bob"}, 8).Return(nil, broken)
			}, result: entity.GrantBatch{Granted: 1, Failed: []string{"bob"}}, err: broken,
		},
		{
			name: "error.partial_individual_create", target: vl, invalidates: true,
			buildUsersMock: func(m *MockusersRepo) {
				m.EXPECT().GrantRecipients(gomock.Any(), entity.ConfigKindMihomo, vl, int64(0), 33).Return([]entity.GrantRecipient{alice, {ID: 4, Name: "bob", SubID: "sub-b"}}, nil)
				m.EXPECT().AcknowledgeGrants(gomock.Any(), int64(14), "", []entity.GrantCredential{{UserID: alice.ID, UUID: fixedClientID}}).Return(nil)
			},
			buildPanelMock: func(m *MockpanelService) {
				options(m)
				m.EXPECT().ClientBinding(gomock.Any(), vl.Panel, "alice").Return(entity.PanelClient{}, nil, entity.ErrPanelClientNotFound)
				m.EXPECT().ClientBinding(gomock.Any(), vl.Panel, "bob").Return(entity.PanelClient{}, nil, entity.ErrPanelClientNotFound)
				m.EXPECT().CreateClients(gomock.Any(), vl.Panel, []entity.ClientSpec{{ID: fixedClientID, Email: "alice", SubID: "s"}, {ID: fixedClientID, Email: "bob", SubID: "sub-b"}}, 8).Return([]string{"alice"}, broken)
			},
			result: entity.GrantBatch{Granted: 1, Failed: []string{"bob"}}, err: broken,
		},
		{name: "error.lookup", target: vl, buildUsersMock: recipients, buildPanelMock: func(m *MockpanelService) {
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

			panel := NewMockpanelService(ctrl)
			if tc.buildPanelMock != nil {
				tc.buildPanelMock(panel)
			}

			fleet := NewMockfleetService(ctrl)
			if tc.invalidates {
				fleet.EXPECT().InvalidateObservations()
			}

			svc := New(users, nodes, panel, fleet)
			svc.genUUID = func() uuid.UUID { return fixedClientID }
			got, err := svc.GrantProfileInbound(context.Background(), 14, 0)
			require.ErrorIs(t, err, tc.err)
			require.Equal(t, tc.result, got)
		})
	}
}
