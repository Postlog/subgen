package device_name_save

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/oas"
)

func TestHandler_DeviceNameSave(t *testing.T) {
	t.Parallel()

	storeErr := errors.New("store")

	tests := []struct {
		name           string
		buildUsersMock func(*MockusersUseCase)
		result         oas.DeviceNameSaveRes
		err            error
	}{
		{
			name: "success",
			buildUsersMock: func(m *MockusersUseCase) {
				m.EXPECT().SaveDeviceName(gomock.Any(), int64(7), entity.DeviceName{HWID: "hwid", Name: "Tablet"}).Return(nil)
			},
			result: &oas.MessageResponse{Message: "Device name saved"},
		},
		{
			name: "error.unknown",
			buildUsersMock: func(m *MockusersUseCase) {
				m.EXPECT().SaveDeviceName(gomock.Any(), int64(7), entity.DeviceName{HWID: "hwid", Name: "Tablet"}).Return(entity.ErrDeviceNotObserved)
			},
			result: &oas.DeviceNameSaveNotFound{ErrMessage: msgUnknownDevice},
		},
		{
			name: "error.invalid_name",
			buildUsersMock: func(m *MockusersUseCase) {
				m.EXPECT().SaveDeviceName(gomock.Any(), int64(7), entity.DeviceName{HWID: "hwid", Name: "Tablet"}).Return(entity.ErrInvalidDeviceName)
			},
			result: &oas.DeviceNameSaveBadRequest{ErrMessage: msgInvalidName},
		},
		{
			name: "error.store",
			buildUsersMock: func(m *MockusersUseCase) {
				m.EXPECT().SaveDeviceName(gomock.Any(), int64(7), entity.DeviceName{HWID: "hwid", Name: "Tablet"}).Return(storeErr)
			},
			err: storeErr,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			users := NewMockusersUseCase(gomock.NewController(t))
			tc.buildUsersMock(users)
			got, err := New(users).DeviceNameSave(t.Context(), &oas.DeviceNameSaveReq{Hwid: "hwid", Name: "Tablet"}, oas.DeviceNameSaveParams{ID: 7})
			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.result, got)
		})
	}
}
