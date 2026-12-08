package fleet

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/postlog/subgen/internal/entity"
)

func TestService_Subscriber(t *testing.T) {
	t.Parallel()

	id := uuid.MustParse("aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa")
	u := entity.User{ID: 1, SubID: "sub"}
	target := entity.PanelTarget{BaseURL: "https://legacy.test"}
	legacy := entity.SubscriptionInbound{NodeID: 5, Target: target, Host: "legacy.test", Inbound: entity.Inbound{ID: 7, Name: "old", Port: 443, Kind: entity.InboundKindVLESS}}
	local := entity.SubscriptionInbound{NodeID: 6, Host: "local.test", UUID: id, Inbound: entity.Inbound{ID: 8, Name: "stored", Port: 443, Kind: entity.InboundKindVLESS, VLESS: &entity.VLESSSettings{StreamInfo: entity.StreamInfo{Network: "tcp", Security: "tls"}}}}
	pending := local
	pending.Pending = true

	pending.UUID = uuid.Nil
	for _, tc := range []struct {
		name                 string
		rows                 []entity.SubscriptionInbound
		buildPanelClientMock func(*MockpanelService)
		want                 []string
		hasUsage             bool
	}{
		{name: "empty"},
		{name: "pending", rows: []entity.SubscriptionInbound{pending}},
		{name: "success.local", rows: []entity.SubscriptionInbound{local}, want: []string{"stored"}},
		{
			name: "success.mixed_outage", rows: []entity.SubscriptionInbound{legacy, local}, want: []string{"stored"},
			buildPanelClientMock: func(m *MockpanelService) {
				m.EXPECT().ListInbounds(gomock.Any(), target).Return(nil, context.DeadlineExceeded)
			},
		},
		{
			name: "success.legacy", rows: []entity.SubscriptionInbound{legacy}, want: []string{"old"}, hasUsage: true,
			buildPanelClientMock: func(m *MockpanelService) {
				m.EXPECT().ListInbounds(gomock.Any(), target).Return([]entity.PanelInbound{{Port: 443, Enable: true, Stats: []entity.PanelClientStat{{Enable: true, UUID: id, SubID: u.SubID}}}}, nil)
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)
			nodes := NewMocknodesRepo(ctrl)
			nodes.EXPECT().SubscriptionInbounds(gomock.Any(), u.ID).Return(tc.rows, nil)

			panel := NewMockpanelService(ctrl)
			if tc.buildPanelClientMock != nil {
				tc.buildPanelClientMock(panel)
			}

			got, usage, err := New(panel, nodes, nil).Subscriber(t.Context(), u)
			require.NoError(t, err)

			var names []string
			for _, p := range got.Proxies {
				names = append(names, p.Name)
				assert.Equal(t, id, p.VLESS.UUID)
			}

			assert.Equal(t, tc.want, names)
			assert.Equal(t, tc.hasUsage, usage)
		})
	}
}

func TestBuildLocalSubscriber_PublicPortOverride(t *testing.T) {
	t.Parallel()

	id := uuid.MustParse("aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa")
	rows := []entity.SubscriptionInbound{
		{
			NodeID: 1, Host: "nl1.example", UUID: id,
			Inbound: entity.Inbound{
				ID: 11, Name: "nl1-xhttp", Port: 24446, PublicPort: 443, Kind: entity.InboundKindVLESS,
				VLESS: &entity.VLESSSettings{StreamInfo: entity.StreamInfo{Network: "xhttp", Security: "reality"}},
			},
		},
		{
			NodeID: 1, Host: "nl1.example",
			Inbound: entity.Inbound{
				ID: 12, Name: "nl1-hy2", Port: 8443, PublicPort: 443, Kind: entity.InboundKindHysteria2,
				Hysteria2: &entity.Hysteria2Settings{Password: "pw"},
			},
		},
		{
			NodeID: 2, Host: "kz1.example", UUID: id,
			Inbound: entity.Inbound{
				ID: 13, Name: "kz1-xhttp", Port: 443, Kind: entity.InboundKindVLESS,
				VLESS: &entity.VLESSSettings{StreamInfo: entity.StreamInfo{Network: "xhttp", Security: "reality"}},
			},
		},
	}

	sub, complete, err := BuildLocalSubscriber("sub", rows)
	require.NoError(t, err)
	require.True(t, complete)
	require.Len(t, sub.Proxies, 3)

	assert.Equal(t, 443, sub.Proxies[0].VLESS.Port)
	assert.Equal(t, 443, sub.Proxies[1].Hysteria2.Port)
	assert.Equal(t, 443, sub.Proxies[2].VLESS.Port)
}
