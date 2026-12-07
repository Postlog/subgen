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

	tt := []struct {
		name   string
		params oas.UsersGetParams

		buildUsersMock  func(m *MockusersRepo)
		buildLinksMock  func(m *MocksublinksService)
		buildStatusMock func(m *MocksubstatusService)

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
			buildLinksMock: func(m *MocksublinksService) {
				m.EXPECT().Links(gomock.Any(), gomock.Any()).Return(map[int64][]entity.SubLink{
					7: {
						{Title: "Mihomo", Value: "http://base/sub/mihomo/tok"},
						{Title: "Clashmi", Value: "clashmi://install-config?url=enc&name=Freedom&overwrite=false&xhwid=true"},
					},
				}, nil)
			},
			buildStatusMock: func(m *MocksubstatusService) {
				m.EXPECT().ClientCounts(gomock.Any(), gomock.Any()).Return(map[int64]entity.SubscriptionClientCounts{
					7: {Observed: 2, Current: 1},
				}, nil)
			},
			result: &oas.UsersGetOK{
				Users: []oas.UsersGetOKUsersItem{{
					ID:   7,
					Name: "alice",
					Sub: oas.UsersGetOKUsersItemSub{
						ObservedClients: 2,
						CurrentClients:  1,
						Links: []oas.UsersGetOKUsersItemSubLinksItem{
							{Title: "Mihomo", Value: "http://base/sub/mihomo/tok"},
							{Title: "Clashmi", Value: "clashmi://install-config?url=enc&name=Freedom&overwrite=false&xhwid=true"},
						},
					},
					Inbounds: []oas.UsersGetOKUsersItemInboundsItem{{
						ID: 3, Label: "force", Port: 8443,
					}},
				}},
				Total:   1,
				Page:    1,
				PerPage: 50,
			},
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
			buildStatusMock: func(m *MocksubstatusService) {
				m.EXPECT().ClientCounts(gomock.Any(), gomock.Any()).Return(map[int64]entity.SubscriptionClientCounts{}, nil)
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
		{
			name:   "error.status",
			params: oas.UsersGetParams{},
			buildUsersMock: func(m *MockusersRepo) {
				m.EXPECT().
					ListPage(gomock.Any(), entity.UserListParams{Limit: 50, Offset: 0}).
					Return(entity.UserPage{Users: []entity.User{{ID: 7, Name: "alice", SubID: subID}}, Total: 1}, nil)
			},
			buildLinksMock: func(m *MocksublinksService) {
				m.EXPECT().Links(gomock.Any(), gomock.Any()).Return(map[int64][]entity.SubLink{}, nil)
			},
			buildStatusMock: func(m *MocksubstatusService) {
				m.EXPECT().ClientCounts(gomock.Any(), gomock.Any()).Return(nil, internalErr)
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

			links := NewMocksublinksService(ctrl)
			if tc.buildLinksMock != nil {
				tc.buildLinksMock(links)
			}

			status := NewMocksubstatusService(ctrl)
			if tc.buildStatusMock != nil {
				tc.buildStatusMock(status)
			}

			res, err := New(users, links, status).UsersGet(context.Background(), tc.params)

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.result, res)
		})
	}
}
