package users

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/postlog/subgen/internal/entity"
)

func TestUseCase_SaveDeviceName(t *testing.T) {
	t.Parallel()

	storeErr := errors.New("store")
	valid := entity.DeviceName{HWID: "abc", Name: strings.Repeat("📱", 80)}

	tests := []struct {
		name           string
		device         entity.DeviceName
		buildUsersMock func(*MockusersRepo)
		err            error
	}{
		{name: "empty", err: entity.ErrInvalidDeviceName},
		{name: "empty.hwid", device: entity.DeviceName{Name: "Desk"}, err: entity.ErrDeviceNotObserved},
		{name: "invalid.length", device: entity.DeviceName{HWID: "abc", Name: valid.Name + "x"}, err: entity.ErrInvalidDeviceName},
		{name: "success.unicode", device: entity.DeviceName{HWID: "abc", Name: " " + valid.Name + " "}, buildUsersMock: func(m *MockusersRepo) {
			m.EXPECT().SaveDeviceName(gomock.Any(), int64(7), valid).Return(nil)
		}},
		{name: "error.store", device: valid, buildUsersMock: func(m *MockusersRepo) {
			m.EXPECT().SaveDeviceName(gomock.Any(), int64(7), valid).Return(storeErr)
		}, err: storeErr},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			users := NewMockusersRepo(gomock.NewController(t))
			if tc.buildUsersMock != nil {
				tc.buildUsersMock(users)
			}

			err := New(users, nil, nil, nil).SaveDeviceName(t.Context(), 7, tc.device)
			require.ErrorIs(t, err, tc.err)
		})
	}
}
