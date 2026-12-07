package device_names_get

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/oas"
)

func TestHandler_DeviceNamesGet(t *testing.T) {
	t.Parallel()

	storeErr := errors.New("store")

	tests := []struct {
		name           string
		buildUsersMock func(*MockusersRepo)
		result         oas.DeviceNamesGetRes
		err            error
	}{
		{
			name: "success",
			buildUsersMock: func(m *MockusersRepo) {
				m.EXPECT().ListDeviceNames(gomock.Any(), int64(7), int32(1)).Return([]entity.DeviceName{{HWID: "abc", Name: "Tablet"}}, true, nil)
			},
			result: &oas.DeviceNamesGetOK{Devices: []oas.DeviceNamesGetOKDevicesItem{{Hwid: "abc", Name: "Tablet"}}, HasMore: true},
		},
		{
			name: "error.store",
			buildUsersMock: func(m *MockusersRepo) {
				m.EXPECT().ListDeviceNames(gomock.Any(), int64(7), int32(1)).Return(nil, false, storeErr)
			},
			err: storeErr,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			users := NewMockusersRepo(gomock.NewController(t))
			tc.buildUsersMock(users)
			got, err := New(users).DeviceNamesGet(t.Context(), oas.DeviceNamesGetParams{ID: 7})
			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.result, got)
		})
	}
}
