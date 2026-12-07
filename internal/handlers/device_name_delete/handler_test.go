package device_name_delete

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/postlog/subgen/internal/oas"
)

func TestHandler_DeviceNameDelete(t *testing.T) {
	t.Parallel()

	storeErr := errors.New("store")

	tests := []struct {
		name           string
		buildUsersMock func(*MockusersRepo)
		result         oas.DeviceNameDeleteRes
		err            error
	}{
		{
			name: "success",
			buildUsersMock: func(m *MockusersRepo) {
				m.EXPECT().DeleteDeviceName(gomock.Any(), int64(7), "hwid").Return(nil)
			},
			result: &oas.MessageResponse{Message: "Device name removed"},
		},
		{
			name: "error.store",
			buildUsersMock: func(m *MockusersRepo) {
				m.EXPECT().DeleteDeviceName(gomock.Any(), int64(7), "hwid").Return(storeErr)
			},
			err: storeErr,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			users := NewMockusersRepo(gomock.NewController(t))
			tc.buildUsersMock(users)
			got, err := New(users).DeviceNameDelete(t.Context(), &oas.DeviceNameDeleteReq{Hwid: "hwid"}, oas.DeviceNameDeleteParams{ID: 7})
			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.result, got)
		})
	}
}
