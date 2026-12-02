package users_get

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

func TestHandler_UsersGet(t *testing.T) {
	const subID = "sub-1"

	internalErr := errors.New("db down")

	liveUser := entity.User{ID: 8, Name: "bob", SubID: "sub-bob", Connections: []entity.Connection{
		{InboundID: 1, Name: "ru"}, {InboundID: 2, Name: "nl"},
	}}
	buildPage := func(m *MockusersRepo) {
		m.EXPECT().ListPage(gomock.Any(), entity.UserListParams{Limit: 50}).Return(entity.UserPage{Users: []entity.User{liveUser}, Total: 1}, nil)
	}

	tt := []struct {
		name   string
		params oas.UsersGetParams

		buildUsersMock func(m *MockusersRepo)
		buildFleetMock func(m *MockfleetService)
		buildLinksMock func(m *MocksublinksService)

		result oas.UsersGetRes
		err    error
	}{
		{
			name:   "success",
			params: oas.UsersGetParams{},
			buildUsersMock: func(m *MockusersRepo) {
				m.EXPECT().
					ListPage(gomock.Any(), entity.UserListParams{Limit: 50, Offset: 0}).
					Return(entity.UserPage{
						Users: []entity.User{{
							ID:    7,
							Name:  "alice",
							SubID: subID,
							Connections: []entity.Connection{{
								InboundID: 3, Node: "RU1", Name: "force", Port: 8443,
							}},
						}},
						Total: 1,
					}, nil)
			},
			buildFleetMock: func(m *MockfleetService) {
				m.EXPECT().PanelFleet(gomock.Any()).Return(&entity.Fleet{Subs: map[string]*entity.Subscriber{subID: {}}, ClientsByInbound: map[int64]map[string]bool{3: {"alice": true}}}, nil)
			},
			buildLinksMock: func(m *MocksublinksService) {
				m.EXPECT().Links(gomock.Any(), gomock.Any()).Return(map[int64][]entity.SubLink{
					7: {
						{Title: "Mihomo", Value: "http://base/sub/mihomo/tok"},
						{Title: "Clashmi", Value: "clashmi://install-config?url=enc&name=Freedom&overwrite=false"},
					},
				}, nil)
			},
			result: &oas.UsersGetOK{
				Users: []oas.UsersGetOKUsersItem{{
					ID:            7,
					Name:          "alice",
					Stats:         oas.NewOptUsersGetOKUsersItemStats(oas.UsersGetOKUsersItemStats{}),
					TrafficStatus: oas.NewOptUsersGetOKUsersItemTrafficStatus(oas.UsersGetOKUsersItemTrafficStatusComplete),
					Sub: oas.NewOptUsersGetOKUsersItemSub(oas.UsersGetOKUsersItemSub{
						Links: []oas.UsersGetOKUsersItemSubLinksItem{
							{Title: "Mihomo", Value: "http://base/sub/mihomo/tok"},
							{Title: "Clashmi", Value: "clashmi://install-config?url=enc&name=Freedom&overwrite=false"},
						},
					}),
					Inbounds: []oas.UsersGetOKUsersItemInboundsItem{{
						ID: 3, Label: "force", Port: 8443, Missing: oas.NewOptBool(false),
					}},
				}},
				Total:   1,
				Page:    1,
				PerPage: 50,
			},
		},
		{
			name:           "success.directory_without_panel_calls",
			params:         oas.UsersGetParams{View: oas.NewOptUsersGetView(oas.UsersGetViewDirectory)},
			buildUsersMock: buildPage,
			buildLinksMock: func(m *MocksublinksService) { m.EXPECT().Links(gomock.Any(), []entity.User{liveUser}).Return(nil, nil) },
			result: &oas.UsersGetOK{Page: 1, PerPage: 50, Total: 1, Users: []oas.UsersGetOKUsersItem{{
				ID: 8, Name: "bob", Sub: oas.NewOptUsersGetOKUsersItemSub(oas.UsersGetOKUsersItemSub{Links: []oas.UsersGetOKUsersItemSubLinksItem{}}),
				Inbounds: []oas.UsersGetOKUsersItemInboundsItem{{ID: 1, Label: "ru"}, {ID: 2, Label: "nl"}},
			}}},
		},
		{
			name:           "success.partial_live_traffic",
			params:         oas.UsersGetParams{View: oas.NewOptUsersGetView(oas.UsersGetViewLive)},
			buildUsersMock: buildPage,
			buildFleetMock: func(m *MockfleetService) {
				m.EXPECT().PanelFleet(gomock.Any()).Return(&entity.Fleet{
					UnreachableNodes: []string{"NL"},
					ClientsByInbound: map[int64]map[string]bool{1: {"bob": true}},
					Subs:             map[string]*entity.Subscriber{"sub-bob": {Up: 29, Down: 51}},
				}, nil)
			},
			result: &oas.UsersGetOK{Page: 1, PerPage: 50, Total: 1, UnreachableNodes: []string{"NL"}, Users: []oas.UsersGetOKUsersItem{{
				ID: 8, Name: "bob", TrafficStatus: oas.NewOptUsersGetOKUsersItemTrafficStatus(oas.UsersGetOKUsersItemTrafficStatusPartial),
				Stats:    oas.NewOptUsersGetOKUsersItemStats(oas.UsersGetOKUsersItemStats{Up: 29, Down: 51}),
				Inbounds: []oas.UsersGetOKUsersItemInboundsItem{{ID: 1, Label: "ru", Missing: oas.NewOptBool(false)}, {ID: 2, Label: "nl"}},
			}}},
		},
		{
			name:   "empty",
			params: oas.UsersGetParams{},
			buildUsersMock: func(m *MockusersRepo) {
				m.EXPECT().
					ListPage(gomock.Any(), entity.UserListParams{Limit: 50, Offset: 0}).
					Return(entity.UserPage{}, nil)
			},
			buildLinksMock: func(m *MocksublinksService) {
				m.EXPECT().Links(gomock.Any(), gomock.Any()).Return(map[int64][]entity.SubLink{}, nil)
			},
			result: &oas.UsersGetOK{
				Users:   []oas.UsersGetOKUsersItem{},
				Total:   0,
				Page:    1,
				PerPage: 50,
			},
		},
		{
			name:   "error.list",
			params: oas.UsersGetParams{},
			buildUsersMock: func(m *MockusersRepo) {
				m.EXPECT().ListPage(gomock.Any(), entity.UserListParams{Limit: 50, Offset: 0}).Return(entity.UserPage{}, internalErr)
			},
			err: internalErr,
		},
		{
			name:   "error.links",
			params: oas.UsersGetParams{},
			buildUsersMock: func(m *MockusersRepo) {
				m.EXPECT().
					ListPage(gomock.Any(), entity.UserListParams{Limit: 50, Offset: 0}).
					Return(entity.UserPage{Users: []entity.User{{ID: 7, Name: "alice", SubID: subID}}, Total: 1}, nil)
			},
			buildLinksMock: func(m *MocksublinksService) {
				m.EXPECT().Links(gomock.Any(), gomock.Any()).Return(nil, internalErr)
			},
			err: internalErr,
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

			fleet := NewMockfleetService(ctrl)
			if tc.buildFleetMock != nil {
				tc.buildFleetMock(fleet)
			}

			links := NewMocksublinksService(ctrl)
			if tc.buildLinksMock != nil {
				tc.buildLinksMock(links)
			}

			res, err := New(users, fleet, links).UsersGet(context.Background(), tc.params)

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.result, res)
		})
	}
}
