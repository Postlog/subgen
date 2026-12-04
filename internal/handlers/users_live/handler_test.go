package users_live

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

func TestHandler_UsersLive(t *testing.T) {
	t.Parallel()

	user := entity.User{ID: 5, Name: "test", SubID: "sub", Connections: []entity.Connection{{InboundID: 3}, {InboundID: 4}}}
	ids := []int64{5}
	dbErr := errors.New("read failed")

	tt := []struct {
		name           string
		buildUsersMock func(*MockusersRepo)
		buildFleetMock func(*MockfleetService)
		result         oas.UsersLiveRes
		err            error
	}{
		{name: "success.partial", buildUsersMock: func(m *MockusersRepo) { m.EXPECT().ListByIDs(gomock.Any(), ids).Return([]entity.User{user}, nil) }, buildFleetMock: func(m *MockfleetService) {
			m.EXPECT().PanelFleet(gomock.Any(), false).Return(&entity.Fleet{ClientsByInbound: map[int64]map[string]bool{3: {}}, Subs: map[string]*entity.Subscriber{"sub": {Up: 7, Down: 9}}, UnreachableNodes: []string{"NL"}}, nil)
		}, result: &oas.UsersLiveOK{UnreachableNodes: []string{"NL"}, Observations: []oas.UsersLiveOKObservationsItem{{ID: 5, MissingInboundIds: []int64{3}, Stats: oas.NewOptUsersLiveOKObservationsItemStats(oas.UsersLiveOKObservationsItemStats{Up: 7, Down: 9}), TrafficStatus: oas.UsersLiveOKObservationsItemTrafficStatusPartial}}}},
		{name: "success.empty", buildUsersMock: func(m *MockusersRepo) { m.EXPECT().ListByIDs(gomock.Any(), ids).Return(nil, nil) }, result: &oas.UsersLiveOK{UnreachableNodes: []string{}, Observations: []oas.UsersLiveOKObservationsItem{}}},
		{name: "error.read", buildUsersMock: func(m *MockusersRepo) { m.EXPECT().ListByIDs(gomock.Any(), ids).Return(nil, dbErr) }, err: dbErr},
	}
	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)
			users := NewMockusersRepo(ctrl)
			tc.buildUsersMock(users)

			fleet := NewMockfleetService(ctrl)
			if tc.buildFleetMock != nil {
				tc.buildFleetMock(fleet)
			}

			out, err := New(users, fleet).UsersLive(context.Background(), oas.UsersLiveParams{ID: ids})
			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.result, out)
		})
	}
}
