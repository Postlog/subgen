package user_subscription_clients

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/oas"
)

func TestHandler_UserSubscriptionClients(t *testing.T) {
	const browser = "Mozilla/5.0 (X11; Linux x86_64; rv:134.0) Gecko/20100101 Firefox/134.0"

	targetErr := errors.New("store")
	tt := []struct {
		name           string
		buildUsersMock func(*MockusersRepo)
		result         oas.UserSubscriptionClientsRes
		err            error
	}{
		{
			name: "success.browser",
			buildUsersMock: func(m *MockusersRepo) {
				clients := []entity.SubscriptionClient{
					{UserAgent: browser, HWID: "test", DeviceName: "Desk"},
					{UserAgent: "curl/8.9"},
				}
				m.EXPECT().SubscriptionClients(gomock.Any(), int64(7)).Return(entity.ConfigVersion{}, clients, nil)
			},
			result: &oas.UserSubscriptionClientsOK{Clients: []oas.UserSubscriptionClientsOKClientsItem{
				{Label: "Firefox 134.0", Platform: "Linux x86_64", UserAgent: browser, Hwid: "test", DeviceName: oas.NewOptString("Desk")},
				{Label: "curl 8.9", UserAgent: "curl/8.9"},
			}},
		},
		{
			name: "error.store",
			buildUsersMock: func(m *MockusersRepo) {
				m.EXPECT().SubscriptionClients(gomock.Any(), int64(7)).Return(entity.ConfigVersion{}, nil, targetErr)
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
			tc.buildUsersMock(users)

			res, err := New(users).UserSubscriptionClients(t.Context(), oas.UserSubscriptionClientsParams{ID: 7})
			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.result, res)
		})
	}
}
