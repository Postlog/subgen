package users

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

func buildSubLinksMock(ctrl *gomock.Controller, setup func(m *MocksubLinksService)) *MocksubLinksService {
	m := NewMocksubLinksService(ctrl)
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

func buildSubstatusMock(ctrl *gomock.Controller, setup func(m *MocksubstatusService)) *MocksubstatusService {
	m := NewMocksubstatusService(ctrl)
	if setup != nil {
		setup(m)
	}

	return m
}

func sampleUser() entity.User {
	return entity.User{
		ID:              1,
		Name:            "alice",
		SubID:           "sub-alice",
		Description:     utils.Ptr("vip"),
		HasCustomConfig: true,
		CreatedAt:       1_700_000_000,
		Connections: []entity.Connection{
			{ID: 10, UserID: 1, InboundID: 100, NodeID: 5, Node: "RU1", Name: "smart", Port: 4433, Kind: entity.InboundKindVLESS},
		},
	}
}

func TestTools_ListUsers(t *testing.T) {
	t.Parallel()

	t.Run("default_omits_links", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		u := sampleUser()
		repo := buildUsersRepoMock(ctrl, func(m *MockusersRepo) {
			m.EXPECT().ListPage(gomock.Any(), entity.UserListParams{Limit: 50, Offset: 0}).
				Return(entity.UserPage{Users: []entity.User{u}, Total: 1}, nil)
		})
		status := buildSubstatusMock(ctrl, func(m *MocksubstatusService) {
			m.EXPECT().ClientCounts(gomock.Any(), []entity.User{u}).
				Return(map[int64]entity.SubscriptionClientCounts{1: {Current: 1, Observed: 2}}, nil)
		})

		_, out, err := New(repo, nil, buildSubLinksMock(ctrl, nil), nil, status).ListUsers(t.Context(), nil, ListUsersInput{})
		require.NoError(t, err)
		require.Len(t, out.Users, 1)
		assert.Empty(t, out.Users[0].Subscription.Links)
		assert.Equal(t, 1, out.Users[0].Subscription.CurrentClients)
		assert.Equal(t, 2, out.Users[0].Subscription.ObservedClients)
		assert.True(t, out.Users[0].HasCustomConfig)
	})

	t.Run("include_links_true_populates_links", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		u := sampleUser()
		repo := buildUsersRepoMock(ctrl, func(m *MockusersRepo) {
			m.EXPECT().ListPage(gomock.Any(), entity.UserListParams{Limit: 200, Offset: 0}).
				Return(entity.UserPage{Users: []entity.User{u}, Total: 1}, nil)
		})
		status := buildSubstatusMock(ctrl, func(m *MocksubstatusService) {
			m.EXPECT().ClientCounts(gomock.Any(), []entity.User{u}).
				Return(map[int64]entity.SubscriptionClientCounts{1: {Current: 1, Observed: 2}}, nil)
		})
		links := buildSubLinksMock(ctrl, func(m *MocksubLinksService) {
			m.EXPECT().Links(gomock.Any(), []entity.User{u}).
				Return(map[int64][]entity.SubLink{1: {{Title: "Mihomo", Value: "https://sub/m/tok"}}}, nil)
		})

		_, out, err := New(repo, nil, links, nil, status).ListUsers(t.Context(), nil, ListUsersInput{PerPage: 999, IncludeLinks: true})
		require.NoError(t, err)
		assert.Equal(t, 200, out.PerPage)
		require.Len(t, out.Users[0].Subscription.Links, 1)
	})
}

func TestTools_GetUser(t *testing.T) {
	t.Parallel()

	t.Run("by_name", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		u := sampleUser()
		repo := buildUsersRepoMock(ctrl, func(m *MockusersRepo) {
			m.EXPECT().GetByName(gomock.Any(), "alice").Return(&u, nil)
		})
		status := buildSubstatusMock(ctrl, func(m *MocksubstatusService) {
			m.EXPECT().ClientCounts(gomock.Any(), []entity.User{u}).
				Return(map[int64]entity.SubscriptionClientCounts{1: {Current: 1, Observed: 2}}, nil)
		})
		links := buildSubLinksMock(ctrl, func(m *MocksubLinksService) {
			m.EXPECT().Links(gomock.Any(), []entity.User{u}).
				Return(map[int64][]entity.SubLink{1: {{Title: "Mihomo", Value: "https://sub/m/tok"}}}, nil)
		})

		_, out, err := New(repo, nil, links, nil, status).GetUser(t.Context(), nil, GetUserInput{Name: utils.Ptr("Alice")})
		require.NoError(t, err)
		assert.Equal(t, "sub-alice", out.User.SubID)
		assert.Equal(t, 1, out.User.Subscription.CurrentClients)
		assert.Equal(t, 2, out.User.Subscription.ObservedClients)
		require.Len(t, out.User.Subscription.Links, 1)
	})

	t.Run("not_found", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		repo := buildUsersRepoMock(ctrl, func(m *MockusersRepo) {
			m.EXPECT().Get(gomock.Any(), int64(42)).Return(nil, sql.ErrNoRows)
		})

		_, _, err := New(repo, nil, nil, nil, nil).GetUser(t.Context(), nil, GetUserInput{ID: utils.Ptr(int64(42))})

		var te *mcpserver.ToolError
		require.ErrorAs(t, err, &te)
		assert.Equal(t, mcpserver.ErrCodeNotFound, te.Code)
	})
}

func TestTools_GetUsersLive(t *testing.T) {
	t.Parallel()

	ctrl := gomock.NewController(t)
	u := sampleUser()
	repo := buildUsersRepoMock(ctrl, func(m *MockusersRepo) {
		m.EXPECT().ListByIDs(gomock.Any(), []int64{1}).Return([]entity.User{u}, nil)
	})
	fl := buildFleetMock(ctrl, func(m *MockfleetService) {
		m.EXPECT().InvalidateObservationsThrottled().Return(true)
		m.EXPECT().PanelFleet(gomock.Any()).Return(&entity.Fleet{
			ClientsByInbound: map[int64]map[string]bool{100: {"alice": true}},
			Subs: map[string]*entity.Subscriber{
				"sub-alice": {SubID: "sub-alice", Up: 100, Down: 200, Total: 1000, Expiry: 999},
			},
		}, nil)
	})

	_, out, err := New(repo, nil, nil, fl, nil).GetUsersLive(t.Context(), nil, GetUsersLiveInput{UserIDs: []int64{1}, Refresh: true})
	require.NoError(t, err)
	require.Len(t, out.Observations, 1)
	assert.Equal(t, "complete", out.Observations[0].TrafficStatus)
	require.NotNil(t, out.Observations[0].Stats)
	assert.Equal(t, int64(200), out.Observations[0].Stats.Down)
}

func TestTools_CreateEditDeleteRecreate(t *testing.T) {
	t.Parallel()

	t.Run("create_with_partial_warning", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		u := sampleUser()
		ops := buildUsersUseCaseMock(ctrl, func(m *MockusersUseCase) {
			m.EXPECT().CreateUser(gomock.Any(), gomock.Any()).Return(&u, errors.New("RU2: panel timeout"))
		})
		links := buildSubLinksMock(ctrl, func(m *MocksubLinksService) {
			m.EXPECT().Links(gomock.Any(), []entity.User{u}).Return(map[int64][]entity.SubLink{}, nil)
		})

		_, out, err := New(nil, ops, links, nil, nil).CreateUser(t.Context(), nil, CreateUserInput{Name: "alice", InboundIDs: []int64{100}})
		require.NoError(t, err)
		assert.Equal(t, int64(1), out.User.ID)
		assert.Equal(t, []string{"RU2: panel timeout"}, out.ProvisioningWarnings)
	})

	t.Run("edit_patch_preserves_inbounds_and_clears_description", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		existing := sampleUser()
		after := existing
		after.Description = nil

		repo := buildUsersRepoMock(ctrl, func(m *MockusersRepo) {
			m.EXPECT().Get(gomock.Any(), int64(1)).Return(&existing, nil)
			m.EXPECT().Get(gomock.Any(), int64(1)).Return(&after, nil)
		})
		ops := buildUsersUseCaseMock(ctrl, func(m *MockusersUseCase) {
			m.EXPECT().EditUser(gomock.Any(), entity.UserEditParams{
				ID:          1,
				InboundIDs:  []int64{100},
				Description: utils.Ptr(""),
			}).Return(nil)
		})

		_, out, err := New(repo, ops, nil, nil, nil).EditUser(t.Context(), nil, EditUserInput{ID: 1, Description: utils.Ptr("")})
		require.NoError(t, err)
		assert.True(t, out.Updated)
		assert.Nil(t, out.User.Description)
		assert.Equal(t, []int64{100}, out.User.InboundIDs)
	})

	t.Run("delete_and_recreate", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		ops := buildUsersUseCaseMock(ctrl, func(m *MockusersUseCase) {
			m.EXPECT().DeleteUser(gomock.Any(), int64(1)).Return(nil)
			m.EXPECT().RecreateUser(gomock.Any(), int64(1)).Return(nil)
		})

		tools := New(nil, ops, nil, nil, nil)

		_, delOut, err := tools.DeleteUser(t.Context(), nil, DeleteUserInput{ID: 1})
		require.NoError(t, err)
		assert.True(t, delOut.Deleted)

		_, recOut, err := tools.RecreateUser(t.Context(), nil, RecreateUserInput{ID: 1})
		require.NoError(t, err)
		assert.True(t, recOut.Recreated)
	})
}
