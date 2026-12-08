package substatus

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/mihomo"
	"github.com/postlog/subgen/internal/mihomo/render"
	"github.com/postlog/subgen/internal/service/fleet"
	"github.com/postlog/subgen/internal/token"
	"github.com/postlog/subgen/internal/utils"
)

const testSecret = "test-secret"

func testDigest(t *testing.T, configID int64, stored mihomo.SubscriptionProfile, publicBase string, user entity.User, rows []entity.SubscriptionInbound) []byte {
	t.Helper()

	sub, complete, err := fleet.BuildLocalSubscriber(user.SubID, rows)
	require.NoError(t, err)
	require.True(t, complete)

	p, err := render.Prepare(render.OptionsFromProfile(configID, stored, publicBase))
	require.NoError(t, err)

	sum := p.DeliveryDigest(sub, token.Make(testSecret, user.SubID), stored.Profile.TitleFor(user.Name), stored.Profile.FilenameFor(user.Name), stored.Profile.UpdateInterval)

	return sum[:]
}

func vlessRow(inboundID int64, name string, port int, clientUUID uuid.UUID) entity.SubscriptionInbound {
	return entity.SubscriptionInbound{
		NodeID:   1,
		NodeName: "N1",
		Host:     "n1.example",
		Inbound: entity.Inbound{
			ID:   inboundID,
			Name: name,
			Port: port,
			Kind: entity.InboundKindVLESS,
			VLESS: &entity.VLESSSettings{
				StreamInfo: entity.StreamInfo{Network: "tcp", Security: "tls"},
			},
		},
		UUID: clientUUID,
	}
}

func TestService_ClientCounts(t *testing.T) {
	const publicBase = "https://sub.example"

	targetErr := errors.New("db down")
	uid1 := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	uid2 := uuid.MustParse("22222222-2222-2222-2222-222222222222")

	alice := entity.User{ID: 1, Name: "alice", SubID: "sub-alice"}
	bob := entity.User{ID: 2, Name: "bob", SubID: "sub-bob"}

	baseProfile := mihomo.SubscriptionProfile{
		BaseYAML: "mode: rule\n",
		Rules: []mihomo.RoutingRule{
			{Type: mihomo.RuleDomain, Value: utils.Ptr("direct.example"), Target: &mihomo.PolicyRef{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr[int64](20)}},
			{Type: mihomo.RuleMatch, Target: &mihomo.PolicyRef{Kind: mihomo.PolicyDirect}},
		},
		Profile: mihomo.Profile{Title: "VPN", Filename: "vpn", UpdateInterval: 24},
	}
	customProfile := mihomo.SubscriptionProfile{
		BaseYAML: "mode: global\n",
		Profile:  mihomo.Profile{Title: "Custom", Filename: "custom", UpdateInterval: 12},
	}

	aliceRowOld := []entity.SubscriptionInbound{vlessRow(10, "smart", 8443, uid1)}
	aliceRowNew := []entity.SubscriptionInbound{vlessRow(10, "smart", 9443, uid1), vlessRow(20, "force", 9443, uid1)}
	bobRows := []entity.SubscriptionInbound{vlessRow(10, "smart", 9443, uid2)}

	aliceOldDigest := testDigest(t, 1, baseProfile, publicBase, alice, aliceRowOld)
	aliceNewDigest := testDigest(t, 1, baseProfile, publicBase, alice, aliceRowNew)
	bobCurrentDigest := testDigest(t, 2, customProfile, publicBase, bob, bobRows)

	baseVer := entity.ConfigVersion{ID: 1, Revision: 5}
	customVer := entity.ConfigVersion{ID: 2, Revision: 1, Personal: true}

	tt := []struct {
		name  string
		users []entity.User

		buildUsersMock   func(m *MockusersRepo)
		buildNodesMock   func(m *MocknodesRepo)
		buildRoutingMock func(m *MockroutingRepo)

		result map[int64]entity.SubscriptionClientCounts
		err    error
	}{
		{
			name:   "empty",
			result: map[int64]entity.SubscriptionClientCounts{},
		},
		{
			name:  "success.no_observations",
			users: []entity.User{alice},
			buildUsersMock: func(m *MockusersRepo) {
				m.EXPECT().SubscriptionClientDeliveries(gomock.Any(), entity.ConfigKindMihomo, []int64{1}).Return(nil, nil)
			},
			result: map[int64]entity.SubscriptionClientCounts{},
		},
		{
			name:  "success.pre_digest_fallback_skips_render",
			users: []entity.User{alice},
			buildUsersMock: func(m *MockusersRepo) {
				m.EXPECT().SubscriptionClientDeliveries(gomock.Any(), entity.ConfigKindMihomo, []int64{1}).Return([]entity.SubscriptionClientDelivery{
					{UserID: 1, Version: baseVer, Target: baseVer},
					{UserID: 1, Version: entity.ConfigVersion{ID: 1, Revision: 4}, Target: baseVer},
				}, nil)
			},
			result: map[int64]entity.SubscriptionClientCounts{
				1: {Observed: 2, Current: 1},
			},
		},
		{
			name:  "success.inbound_change_marks_stale_despite_same_revision",
			users: []entity.User{alice, bob},
			buildUsersMock: func(m *MockusersRepo) {
				m.EXPECT().SubscriptionClientDeliveries(gomock.Any(), entity.ConfigKindMihomo, []int64{1, 2}).Return([]entity.SubscriptionClientDelivery{
					{UserID: 1, Version: baseVer, Target: baseVer, DeliveredDigest: aliceOldDigest},
					{UserID: 1, Version: baseVer, Target: baseVer, DeliveredDigest: aliceNewDigest},
					{UserID: 2, Version: customVer, Target: customVer, DeliveredDigest: bobCurrentDigest},
				}, nil)
			},
			buildNodesMock: func(m *MocknodesRepo) {
				m.EXPECT().SubscriptionInboundsByUsers(gomock.Any(), []int64{1, 2}).Return(map[int64][]entity.SubscriptionInbound{
					1: aliceRowNew,
					2: bobRows,
				}, nil)
			},
			buildRoutingMock: func(m *MockroutingRepo) {
				m.EXPECT().SubscriptionProfiles(gomock.Any(), []int64{1, 2}).Return(
					map[int64]mihomo.SubscriptionProfile{1: baseProfile, 2: customProfile},
					map[int64]entity.ConfigVersion{1: baseVer, 2: customVer},
					nil,
				)
			},
			result: map[int64]entity.SubscriptionClientCounts{
				1: {Observed: 2, Current: 1},
				2: {Observed: 1, Current: 1},
			},
		},
		{
			name:  "success.legacy_binding_skips_profiles_and_falls_back_to_version",
			users: []entity.User{alice},
			buildUsersMock: func(m *MockusersRepo) {
				m.EXPECT().SubscriptionClientDeliveries(gomock.Any(), entity.ConfigKindMihomo, []int64{1}).Return([]entity.SubscriptionClientDelivery{
					{UserID: 1, Version: baseVer, Target: baseVer, DeliveredDigest: aliceOldDigest},
				}, nil)
			},
			buildNodesMock: func(m *MocknodesRepo) {
				m.EXPECT().SubscriptionInboundsByUsers(gomock.Any(), []int64{1}).Return(map[int64][]entity.SubscriptionInbound{
					1: {{NodeID: 1, Host: "n1.example", Inbound: entity.Inbound{ID: 10, Kind: entity.InboundKindVLESS}}},
				}, nil)
			},
			result: map[int64]entity.SubscriptionClientCounts{
				1: {Observed: 1, Current: 1},
			},
		},
		{
			name:  "success.mixed_digest_and_pre_digest_use_same_profile_snapshot",
			users: []entity.User{alice},
			buildUsersMock: func(m *MockusersRepo) {
				// Deliveries saw revision 5, while SubscriptionProfiles sees concurrent bump to revision 6.
				m.EXPECT().SubscriptionClientDeliveries(gomock.Any(), entity.ConfigKindMihomo, []int64{1}).Return([]entity.SubscriptionClientDelivery{
					{UserID: 1, Version: baseVer, Target: baseVer, DeliveredDigest: aliceNewDigest},
					{UserID: 1, Version: baseVer, Target: baseVer},
				}, nil)
			},
			buildNodesMock: func(m *MocknodesRepo) {
				m.EXPECT().SubscriptionInboundsByUsers(gomock.Any(), []int64{1}).Return(map[int64][]entity.SubscriptionInbound{
					1: aliceRowNew,
				}, nil)
			},
			buildRoutingMock: func(m *MockroutingRepo) {
				bumped := entity.ConfigVersion{ID: 1, Revision: 6}
				m.EXPECT().SubscriptionProfiles(gomock.Any(), []int64{1}).Return(
					map[int64]mihomo.SubscriptionProfile{1: baseProfile},
					map[int64]entity.ConfigVersion{1: bumped},
					nil,
				)
			},
			result: map[int64]entity.SubscriptionClientCounts{
				// Digest row matches rendered profile; pre-digest row compares against bumped revision 6 -> stale.
				1: {Observed: 2, Current: 1},
			},
		},
		{
			name:  "success.pending_and_hysteria2_inbounds",
			users: []entity.User{alice},
			buildUsersMock: func(m *MockusersRepo) {
				hy2Rows := []entity.SubscriptionInbound{
					{NodeID: 1, Host: "n1.example", Inbound: entity.Inbound{ID: 10, Kind: entity.InboundKindVLESS}, Pending: true},
					{NodeID: 1, Host: "cn.example", Inbound: entity.Inbound{
						ID: 20, Name: "hy2", Port: 443, Kind: entity.InboundKindHysteria2,
						Hysteria2: &entity.Hysteria2Settings{Password: "pw"},
					}},
				}
				d := testDigest(t, 1, baseProfile, publicBase, alice, hy2Rows)
				m.EXPECT().SubscriptionClientDeliveries(gomock.Any(), entity.ConfigKindMihomo, []int64{1}).Return([]entity.SubscriptionClientDelivery{
					{UserID: 1, Version: baseVer, Target: baseVer, DeliveredDigest: d},
				}, nil)
			},
			buildNodesMock: func(m *MocknodesRepo) {
				m.EXPECT().SubscriptionInboundsByUsers(gomock.Any(), []int64{1}).Return(map[int64][]entity.SubscriptionInbound{
					1: {
						{NodeID: 1, Host: "n1.example", Inbound: entity.Inbound{ID: 10, Kind: entity.InboundKindVLESS}, Pending: true},
						{NodeID: 1, Host: "cn.example", Inbound: entity.Inbound{
							ID: 20, Name: "hy2", Port: 443, Kind: entity.InboundKindHysteria2,
							Hysteria2: &entity.Hysteria2Settings{Password: "pw"},
						}},
					},
				}, nil)
			},
			buildRoutingMock: func(m *MockroutingRepo) {
				m.EXPECT().SubscriptionProfiles(gomock.Any(), []int64{1}).Return(
					map[int64]mihomo.SubscriptionProfile{1: baseProfile},
					map[int64]entity.ConfigVersion{1: baseVer},
					nil,
				)
			},
			result: map[int64]entity.SubscriptionClientCounts{
				1: {Observed: 1, Current: 1},
			},
		},
		{
			name:  "error.deliveries",
			users: []entity.User{alice},
			buildUsersMock: func(m *MockusersRepo) {
				m.EXPECT().SubscriptionClientDeliveries(gomock.Any(), entity.ConfigKindMihomo, []int64{1}).Return(nil, targetErr)
			},
			err: targetErr,
		},
		{
			name:  "error.inbounds",
			users: []entity.User{alice},
			buildUsersMock: func(m *MockusersRepo) {
				m.EXPECT().SubscriptionClientDeliveries(gomock.Any(), entity.ConfigKindMihomo, []int64{1}).Return([]entity.SubscriptionClientDelivery{
					{UserID: 1, Version: baseVer, Target: baseVer, DeliveredDigest: aliceOldDigest},
				}, nil)
			},
			buildNodesMock: func(m *MocknodesRepo) {
				m.EXPECT().SubscriptionInboundsByUsers(gomock.Any(), []int64{1}).Return(nil, targetErr)
			},
			err: targetErr,
		},
		{
			name:  "error.profiles",
			users: []entity.User{alice},
			buildUsersMock: func(m *MockusersRepo) {
				m.EXPECT().SubscriptionClientDeliveries(gomock.Any(), entity.ConfigKindMihomo, []int64{1}).Return([]entity.SubscriptionClientDelivery{
					{UserID: 1, Version: baseVer, Target: baseVer, DeliveredDigest: aliceOldDigest},
				}, nil)
			},
			buildNodesMock: func(m *MocknodesRepo) {
				m.EXPECT().SubscriptionInboundsByUsers(gomock.Any(), []int64{1}).Return(map[int64][]entity.SubscriptionInbound{1: aliceRowNew}, nil)
			},
			buildRoutingMock: func(m *MockroutingRepo) {
				m.EXPECT().SubscriptionProfiles(gomock.Any(), []int64{1}).Return(nil, nil, targetErr)
			},
			err: targetErr,
		},
	}

	t.Parallel()

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)

			users := NewMockusersRepo(ctrl)
			if tc.buildUsersMock != nil {
				tc.buildUsersMock(users)
			}

			nodes := NewMocknodesRepo(ctrl)
			if tc.buildNodesMock != nil {
				tc.buildNodesMock(nodes)
			}

			routing := NewMockroutingRepo(ctrl)
			if tc.buildRoutingMock != nil {
				tc.buildRoutingMock(routing)
			}

			got, err := New(users, nodes, routing, testSecret, publicBase).ClientCounts(context.Background(), tc.users)

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.result, got)
		})
	}
}

func TestService_UserClients(t *testing.T) {
	const publicBase = "https://sub.example"

	targetErr := errors.New("db down")
	uid := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	alice := entity.User{ID: 7, Name: "alice", SubID: "sub-alice"}
	baseVer := entity.ConfigVersion{ID: 1, Revision: 5}
	baseProfile := mihomo.SubscriptionProfile{
		BaseYAML: "mode: rule\n",
		Rules: []mihomo.RoutingRule{
			{Type: mihomo.RuleDomain, Value: utils.Ptr("direct.example"), Target: &mihomo.PolicyRef{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr[int64](20)}},
			{Type: mihomo.RuleMatch, Target: &mihomo.PolicyRef{Kind: mihomo.PolicyDirect}},
		},
		Profile: mihomo.Profile{Title: "VPN", Filename: "vpn", UpdateInterval: 24},
	}

	rowsOld := []entity.SubscriptionInbound{vlessRow(10, "smart", 8443, uid)}
	rowsNew := []entity.SubscriptionInbound{vlessRow(10, "smart", 9443, uid), vlessRow(20, "force", 9443, uid)}
	oldDigest := testDigest(t, 1, baseProfile, publicBase, alice, rowsOld)
	newDigest := testDigest(t, 1, baseProfile, publicBase, alice, rowsNew)

	tt := []struct {
		name string

		buildUsersMock   func(m *MockusersRepo)
		buildNodesMock   func(m *MocknodesRepo)
		buildRoutingMock func(m *MockroutingRepo)

		wantTarget  entity.ConfigVersion
		wantClients []entity.SubscriptionClient
		err         error
	}{
		{
			name: "empty.no_clients",
			buildUsersMock: func(m *MockusersRepo) {
				m.EXPECT().SubscriptionClients(gomock.Any(), int64(7)).Return(entity.SubscriptionClientHistory{
					UserName: alice.Name, SubID: alice.SubID, Target: baseVer, Clients: []entity.SubscriptionClient{},
				}, nil)
			},
			wantTarget:  baseVer,
			wantClients: []entity.SubscriptionClient{},
		},
		{
			name: "success.pre_digest_skips_render",
			buildUsersMock: func(m *MockusersRepo) {
				m.EXPECT().SubscriptionClients(gomock.Any(), int64(7)).Return(entity.SubscriptionClientHistory{
					UserName: alice.Name, SubID: alice.SubID, Target: baseVer,
					Clients: []entity.SubscriptionClient{
						{UserAgent: "ua", Version: baseVer},
						{UserAgent: "old", Version: entity.ConfigVersion{ID: 99, Revision: 5}},
					},
				}, nil)
			},
			wantTarget: baseVer,
			wantClients: []entity.SubscriptionClient{
				{UserAgent: "ua", Version: baseVer, Current: true},
				{UserAgent: "old", Version: entity.ConfigVersion{ID: 99, Revision: 5}, Current: false},
			},
		},
		{
			name: "success.mixed_digest_and_pre_digest",
			buildUsersMock: func(m *MockusersRepo) {
				m.EXPECT().SubscriptionClients(gomock.Any(), int64(7)).Return(entity.SubscriptionClientHistory{
					UserName: alice.Name, SubID: alice.SubID, Target: baseVer,
					Clients: []entity.SubscriptionClient{
						{UserAgent: "stale-same-ver", Version: baseVer, DeliveredDigest: oldDigest},
						{UserAgent: "stale-diff-cfg", Version: entity.ConfigVersion{ID: 99, Revision: 5}, DeliveredDigest: oldDigest},
						{UserAgent: "fresh", Version: baseVer, DeliveredDigest: newDigest},
						{UserAgent: "legacy", Version: baseVer},
					},
				}, nil)
			},
			buildNodesMock: func(m *MocknodesRepo) {
				m.EXPECT().SubscriptionInbounds(gomock.Any(), int64(7)).Return(rowsNew, nil)
			},
			buildRoutingMock: func(m *MockroutingRepo) {
				m.EXPECT().SubscriptionProfile(gomock.Any(), int64(7)).Return(baseProfile, baseVer, nil)
			},
			wantTarget: baseVer,
			wantClients: []entity.SubscriptionClient{
				{UserAgent: "stale-same-ver", Version: baseVer, DeliveredDigest: oldDigest, Current: false, ContentChanged: true},
				{UserAgent: "stale-diff-cfg", Version: entity.ConfigVersion{ID: 99, Revision: 5}, DeliveredDigest: oldDigest, Current: false, ContentChanged: false},
				{UserAgent: "fresh", Version: baseVer, DeliveredDigest: newDigest, Current: true},
				{UserAgent: "legacy", Version: baseVer, Current: true},
			},
		},
		{
			name: "success.legacy_binding_falls_back_to_version",
			buildUsersMock: func(m *MockusersRepo) {
				m.EXPECT().SubscriptionClients(gomock.Any(), int64(7)).Return(entity.SubscriptionClientHistory{
					UserName: alice.Name, SubID: alice.SubID, Target: baseVer,
					Clients: []entity.SubscriptionClient{{UserAgent: "ua", Version: baseVer, DeliveredDigest: oldDigest}},
				}, nil)
			},
			buildNodesMock: func(m *MocknodesRepo) {
				m.EXPECT().SubscriptionInbounds(gomock.Any(), int64(7)).Return([]entity.SubscriptionInbound{
					{NodeID: 1, Host: "n1.example", Inbound: entity.Inbound{ID: 10, Kind: entity.InboundKindVLESS}},
				}, nil)
			},
			wantTarget:  baseVer,
			wantClients: []entity.SubscriptionClient{{UserAgent: "ua", Version: baseVer, DeliveredDigest: oldDigest, Current: true}},
		},
		{
			name: "error.not_found_concurrent_delete",
			buildUsersMock: func(m *MockusersRepo) {
				m.EXPECT().SubscriptionClients(gomock.Any(), int64(7)).Return(entity.SubscriptionClientHistory{
					UserName: alice.Name, SubID: alice.SubID, Target: baseVer,
					Clients: []entity.SubscriptionClient{{UserAgent: "ua", Version: baseVer, DeliveredDigest: oldDigest}},
				}, nil)
			},
			buildNodesMock: func(m *MocknodesRepo) {
				m.EXPECT().SubscriptionInbounds(gomock.Any(), int64(7)).Return(rowsNew, nil)
			},
			buildRoutingMock: func(m *MockroutingRepo) {
				m.EXPECT().SubscriptionProfile(gomock.Any(), int64(7)).Return(mihomo.SubscriptionProfile{}, entity.ConfigVersion{}, entity.ErrUserNotFound)
			},
			err: entity.ErrUserNotFound,
		},
		{
			name: "error.not_found",
			buildUsersMock: func(m *MockusersRepo) {
				m.EXPECT().SubscriptionClients(gomock.Any(), int64(7)).Return(entity.SubscriptionClientHistory{}, entity.ErrUserNotFound)
			},
			err: entity.ErrUserNotFound,
		},
		{
			name: "error.inbounds",
			buildUsersMock: func(m *MockusersRepo) {
				m.EXPECT().SubscriptionClients(gomock.Any(), int64(7)).Return(entity.SubscriptionClientHistory{
					UserName: alice.Name, SubID: alice.SubID, Target: baseVer,
					Clients: []entity.SubscriptionClient{{UserAgent: "ua", Version: baseVer, DeliveredDigest: oldDigest}},
				}, nil)
			},
			buildNodesMock: func(m *MocknodesRepo) {
				m.EXPECT().SubscriptionInbounds(gomock.Any(), int64(7)).Return(nil, targetErr)
			},
			err: targetErr,
		},
		{
			name: "error.profile",
			buildUsersMock: func(m *MockusersRepo) {
				m.EXPECT().SubscriptionClients(gomock.Any(), int64(7)).Return(entity.SubscriptionClientHistory{
					UserName: alice.Name, SubID: alice.SubID, Target: baseVer,
					Clients: []entity.SubscriptionClient{{UserAgent: "ua", Version: baseVer, DeliveredDigest: oldDigest}},
				}, nil)
			},
			buildNodesMock: func(m *MocknodesRepo) {
				m.EXPECT().SubscriptionInbounds(gomock.Any(), int64(7)).Return(rowsNew, nil)
			},
			buildRoutingMock: func(m *MockroutingRepo) {
				m.EXPECT().SubscriptionProfile(gomock.Any(), int64(7)).Return(mihomo.SubscriptionProfile{}, entity.ConfigVersion{}, targetErr)
			},
			err: targetErr,
		},
	}

	t.Parallel()

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)

			users := NewMockusersRepo(ctrl)
			if tc.buildUsersMock != nil {
				tc.buildUsersMock(users)
			}

			nodes := NewMocknodesRepo(ctrl)
			if tc.buildNodesMock != nil {
				tc.buildNodesMock(nodes)
			}

			routing := NewMockroutingRepo(ctrl)
			if tc.buildRoutingMock != nil {
				tc.buildRoutingMock(routing)
			}

			target, clients, err := New(users, nodes, routing, testSecret, publicBase).UserClients(context.Background(), 7)

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.wantTarget, target)
			assert.Equal(t, tc.wantClients, clients)
		})
	}
}
