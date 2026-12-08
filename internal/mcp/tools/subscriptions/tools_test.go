package subscriptions

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/postlog/subgen/internal/entity"
	mcpserver "github.com/postlog/subgen/internal/mcp/server"
	"github.com/postlog/subgen/internal/mihomo"
	"github.com/postlog/subgen/internal/utils"
)

func buildUsersRepoMock(ctrl *gomock.Controller, setup func(m *MockusersRepo)) *MockusersRepo {
	m := NewMockusersRepo(ctrl)
	if setup != nil {
		setup(m)
	}

	return m
}

func buildUsersUseCaseMock(ctrl *gomock.Controller, setup func(m *MockusersUseCase)) *MockusersUseCase {
	m := NewMockusersUseCase(ctrl)
	if setup != nil {
		setup(m)
	}

	return m
}

func buildFleetMock(ctrl *gomock.Controller, setup func(m *MockfleetService)) *MockfleetService {
	m := NewMockfleetService(ctrl)
	if setup != nil {
		setup(m)
	}

	return m
}

func buildRoutingMock(ctrl *gomock.Controller, setup func(m *MockroutingRepo)) *MockroutingRepo {
	m := NewMockroutingRepo(ctrl)
	if setup != nil {
		setup(m)
	}

	return m
}

func buildSubstatusMock(ctrl *gomock.Controller, setup func(m *MocksubstatusService)) *MocksubstatusService {
	m := NewMocksubstatusService(ctrl)
	if setup != nil {
		setup(m)
	}

	return m
}

func TestTools_SubscriptionClients_And_Devices(t *testing.T) {
	t.Parallel()

	t.Run("list_clients_sanitizes_headers", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		status := buildSubstatusMock(ctrl, func(m *MocksubstatusService) {
			m.EXPECT().UserClients(gomock.Any(), int64(1)).Return(
				entity.ConfigVersion{ID: 1, Revision: 5, Personal: false},
				[]entity.SubscriptionClient{
					{
						UserAgent:      "ClashMi/1.0.15 platform/ios\r\n\x00",
						HWID:           "dev-1\x00",
						DeviceName:     "iPhone",
						Version:        entity.ConfigVersion{ID: 1, Revision: 5},
						Current:        false,
						ContentChanged: true,
						FetchedAt:      1_700_000_000,
					},
				},
				nil,
			)
		})

		_, out, err := New(nil, nil, nil, nil, status, "secret", "https://sub.example").ListUserSubscriptionClients(t.Context(), nil, ListSubscriptionClientsInput{UserID: 1})
		require.NoError(t, err)
		require.Len(t, out.Clients, 1)
		assert.Equal(t, "ClashMi/1.0.15 platform/ios", out.Clients[0].UserAgent)
		assert.Equal(t, "Clash Mi 1.0.15", out.Clients[0].Label)
		assert.Equal(t, "iOS", out.Clients[0].Platform)
		assert.Equal(t, "dev-1", out.Clients[0].HWID)
		assert.False(t, out.Clients[0].Current)
		assert.True(t, out.Clients[0].ContentChanged)
	})

	t.Run("save_device_name_validation_error", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		ops := buildUsersUseCaseMock(ctrl, func(m *MockusersUseCase) {
			m.EXPECT().SaveDeviceName(gomock.Any(), int64(1), entity.DeviceName{HWID: "h1", Name: "Mac"}).Return(entity.ErrDeviceNotObserved)
		})

		_, _, err := New(nil, ops, nil, nil, nil, "", "").SaveUserDeviceName(t.Context(), nil, SaveDeviceNameInput{UserID: 1, HWID: "h1", Name: "Mac"})

		var te *mcpserver.ToolError
		require.ErrorAs(t, err, &te)
		assert.Equal(t, mcpserver.ErrCodeValidation, te.Code)
	})

	t.Run("delete_and_clear_clients_and_device", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		repo := buildUsersRepoMock(ctrl, func(m *MockusersRepo) {
			m.EXPECT().DeleteSubscriptionClient(gomock.Any(), int64(1), entity.ConfigKindMihomo, "UA", "H").Return(nil)
			m.EXPECT().ClearSubscriptionClients(gomock.Any(), int64(1), entity.ConfigKindMihomo).Return(nil)
			m.EXPECT().ListDeviceNames(gomock.Any(), int64(1), int32(1)).Return([]entity.DeviceName{{HWID: "H", Name: "Phone"}}, false, nil)
			m.EXPECT().DeleteDeviceName(gomock.Any(), int64(1), "H").Return(nil)
		})

		tools := New(repo, nil, nil, nil, nil, "", "")

		_, dOut, err := tools.DeleteUserSubscriptionClient(t.Context(), nil, DeleteSubscriptionClientInput{UserID: 1, UserAgent: "UA", HWID: "H"})
		require.NoError(t, err)
		assert.True(t, dOut.Deleted)

		_, cOut, err := tools.ClearUserSubscriptionClients(t.Context(), nil, ClearSubscriptionClientsInput{UserID: 1})
		require.NoError(t, err)
		assert.True(t, cOut.Cleared)

		_, lOut, err := tools.ListUserDeviceNames(t.Context(), nil, ListDeviceNamesInput{UserID: 1})
		require.NoError(t, err)
		require.Len(t, lOut.Devices, 1)

		_, ddOut, err := tools.DeleteUserDeviceName(t.Context(), nil, DeleteDeviceNameInput{UserID: 1, HWID: "H"})
		require.NoError(t, err)
		assert.True(t, ddOut.Deleted)
	})
}

func TestTools_RenderUserSubscription(t *testing.T) {
	t.Parallel()

	ctrl := gomock.NewController(t)
	uid := uuid.New()
	u := entity.User{ID: 1, Name: "alice", SubID: "sub-alice"}

	repo := buildUsersRepoMock(ctrl, func(m *MockusersRepo) {
		m.EXPECT().Get(gomock.Any(), int64(1)).Return(&u, nil)
	})
	fl := buildFleetMock(ctrl, func(m *MockfleetService) {
		m.EXPECT().Subscriber(gomock.Any(), u).Return(&entity.Subscriber{
			SubID: "sub-alice",
			Up:    10,
			Down:  20,
			Total: 100,
			Proxies: []entity.Proxy{
				{
					Name:      "ru-vless",
					InboundID: 10,
					VLESS: &entity.VLESSProxy{
						Server:   "1.2.3.4",
						Port:     443,
						UUID:     uid,
						Network:  "tcp",
						Security: "none",
					},
				},
			},
		}, true, nil)
	})
	routing := buildRoutingMock(ctrl, func(m *MockroutingRepo) {
		m.EXPECT().SubscriptionProfile(gomock.Any(), int64(1)).Return(
			mihomo.SubscriptionProfile{
				Profile: mihomo.Profile{Title: "subgen", Filename: "subgen.yaml", UpdateInterval: 24, ProxiesInterval: 1800},
				Providers: []mihomo.RuleProvider{
					{
						ID:       7,
						Name:     "custom-direct",
						Source:   mihomo.RuleProviderAuthored,
						Behavior: "classical",
						Format:   "text",
						Interval: 3600,
						Matchers: []mihomo.RoutingRule{
							{Type: mihomo.RuleDomainSuffix, Value: utils.Ptr("example.org")},
						},
					},
				},
			},
			entity.ConfigVersion{ID: 1, Revision: 3, Personal: false},
			nil,
		)
	})

	_, out, err := New(repo, nil, fl, routing, nil, "test-secret", "https://sub.example").RenderUserSubscription(t.Context(), nil, RenderSubscriptionInput{UserID: utils.Ptr(int64(1))})
	require.NoError(t, err)
	assert.Equal(t, int64(3), out.Revision)
	assert.Equal(t, 1, out.ProxiesCount)
	assert.Equal(t, []string{"ru-vless"}, out.ProxyNames)
	assert.Contains(t, out.YAML, "proxy-providers:")
	assert.Contains(t, out.YAML, "/proxies")
	assert.Contains(t, out.YAML, "interval: 1800")
	assert.NotContains(t, out.YAML, uid.String())
	assert.Contains(t, out.YAML, "/sub/mihomo/")
	assert.Contains(t, out.YAML, "/rules/custom-direct")
	assert.Contains(t, out.AuthoredRuleProviders["custom-direct"], "DOMAIN-SUFFIX,example.org")
	assert.Contains(t, out.SubscriptionUserinfo, "download=20")
}

func TestTools_GetFleetSnapshot(t *testing.T) {
	t.Parallel()

	ctrl := gomock.NewController(t)
	fl := buildFleetMock(ctrl, func(m *MockfleetService) {
		m.EXPECT().Fleet(gomock.Any()).Return(&entity.Fleet{
			UnreachableNodes: []string{"RU2"},
			Subs: map[string]*entity.Subscriber{
				"sub-alice": {
					SubID:  "sub-alice",
					Emails: []string{"alice"},
					Down:   500,
					Proxies: []entity.Proxy{
						{
							Name:      "hy2-main",
							InboundID: 11,
							Hysteria2: &entity.Hysteria2Proxy{Server: "1.2.3.4", Port: 443, Password: "pw"},
						},
					},
				},
			},
		}, nil)
	})
	repo := buildUsersRepoMock(ctrl, func(m *MockusersRepo) {
		m.EXPECT().List(gomock.Any()).Return([]entity.User{{ID: 7, Name: "alice", SubID: "sub-alice"}}, nil)
	})

	_, out, err := New(repo, nil, fl, nil, nil, "", "").GetFleetSnapshot(t.Context(), nil, GetFleetSnapshotInput{})
	require.NoError(t, err)
	assert.Equal(t, []string{"RU2"}, out.UnreachableNodes)
	require.Len(t, out.Subscribers, 1)
	assert.Equal(t, int64(7), *out.Subscribers[0].UserID)
	require.Len(t, out.Subscribers[0].Proxies, 1)
	assert.Equal(t, entity.InboundKindHysteria2, out.Subscribers[0].Proxies[0].Kind)
}
