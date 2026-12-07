package user_subscription_client_delete

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/oas"
)

func TestHandler_UserSubscriptionClientDelete(t *testing.T) {
	t.Parallel()

	storeErr := errors.New("store")

	tests := []struct {
		name           string
		buildUsersMock func(*MockusersRepo)
		result         oas.UserSubscriptionClientDeleteRes
		err            error
	}{
		{
			name: "success",
			buildUsersMock: func(m *MockusersRepo) {
				m.EXPECT().DeleteSubscriptionClient(gomock.Any(), int64(7), entity.ConfigKindMihomo, "agent", "hwid").Return(nil)
			},
			result: &oas.MessageResponse{Message: "Client record deleted"},
		},
		{
			name: "error.store",
			buildUsersMock: func(m *MockusersRepo) {
				m.EXPECT().DeleteSubscriptionClient(gomock.Any(), int64(7), entity.ConfigKindMihomo, "agent", "hwid").Return(storeErr)
			},
			err: storeErr,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			users := NewMockusersRepo(gomock.NewController(t))
			tc.buildUsersMock(users)
			got, err := New(users).UserSubscriptionClientDelete(t.Context(), &oas.UserSubscriptionClientDeleteReq{UserAgent: "agent", Hwid: "hwid"}, oas.UserSubscriptionClientDeleteParams{ID: 7})
			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.result, got)
		})
	}
}
