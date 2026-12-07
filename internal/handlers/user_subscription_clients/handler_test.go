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
		name            string
		buildStatusMock func(*MocksubstatusService)
		result          oas.UserSubscriptionClientsRes
		err             error
	}{
		{
			name: "success.browser",
			buildStatusMock: func(m *MocksubstatusService) {
				clients := []entity.SubscriptionClient{
					{UserAgent: browser, HWID: "test", DeviceName: "Desk", ContentChanged: true},
					{UserAgent: "curl/8.9"},
				}
				m.EXPECT().UserClients(gomock.Any(), int64(7)).Return(entity.ConfigVersion{}, clients, nil)
			},
			result: &oas.UserSubscriptionClientsOK{Clients: []oas.UserSubscriptionClientsOKClientsItem{
				{Label: "Firefox 134.0", Platform: "Linux x86_64", UserAgent: browser, Hwid: "test", DeviceName: oas.NewOptString("Desk"), ContentChanged: oas.NewOptBool(true)},
				{Label: "curl 8.9", UserAgent: "curl/8.9"},
			}},
		},
		{
			name: "notfound.user",
			buildStatusMock: func(m *MocksubstatusService) {
				m.EXPECT().UserClients(gomock.Any(), int64(7)).Return(entity.ConfigVersion{}, nil, entity.ErrUserNotFound)
			},
			result: &oas.UserSubscriptionClientsNotFound{ErrMessage: msgUserNotFound},
		},
		{
			name: "error.store",
			buildStatusMock: func(m *MocksubstatusService) {
				m.EXPECT().UserClients(gomock.Any(), int64(7)).Return(entity.ConfigVersion{}, nil, targetErr)
			},
			err: targetErr,
		},
	}

	t.Parallel()

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)
			status := NewMocksubstatusService(ctrl)
			tc.buildStatusMock(status)

			res, err := New(status).UserSubscriptionClients(t.Context(), oas.UserSubscriptionClientsParams{ID: 7})
			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.result, res)
		})
	}
}
