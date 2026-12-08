package proxies

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/postlog/subgen/internal/entity"
)

func TestService_Save(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		in        entity.OutboundProxy
		setup     func(repo *MockproxiesRepo, fleet *MockfleetService)
		wantID    int64
		wantErrIs error
	}{
		{
			name: "success.create_dedupes_targets_and_invalidates",
			in: entity.OutboundProxy{
				Name:          "  RU1 SOCKS5  ",
				URL:           "  socks5://172.18.0.1:10898  ",
				Enabled:       true,
				NodeIDs:       []int64{3, 1, 3, 0},
				RuleProviders: []entity.RuleProviderTarget{{ConfigID: 1, Name: "ru"}, {ConfigID: 1, Name: "ru"}, {ConfigID: 0, Name: "bad"}},
			},
			setup: func(repo *MockproxiesRepo, fleet *MockfleetService) {
				repo.EXPECT().Create(gomock.Any(), entity.OutboundProxy{
					Name:          "RU1 SOCKS5",
					URL:           "socks5://172.18.0.1:10898",
					Enabled:       true,
					NodeIDs:       []int64{1, 3},
					RuleProviders: []entity.RuleProviderTarget{{ConfigID: 1, Name: "ru"}},
				}).Return(int64(9), nil)
				fleet.EXPECT().InvalidateObservations()
			},
			wantID: 9,
		},
		{
			name: "success.update",
			in: entity.OutboundProxy{
				ID:      4,
				Name:    "KZ1 HTTP",
				URL:     "http://127.0.0.1:3128",
				Enabled: false,
			},
			setup: func(repo *MockproxiesRepo, fleet *MockfleetService) {
				repo.EXPECT().Update(gomock.Any(), entity.OutboundProxy{
					ID:      4,
					Name:    "KZ1 HTTP",
					URL:     "http://127.0.0.1:3128",
					Enabled: false,
				}).Return(nil)
				fleet.EXPECT().InvalidateObservations()
			},
			wantID: 4,
		},
		{
			name:      "error.empty_name",
			in:        entity.OutboundProxy{Name: "   ", URL: "socks5://127.0.0.1:1080"},
			wantErrIs: entity.ErrValidationProxyName,
		},
		{
			name:      "error.invalid_url",
			in:        entity.OutboundProxy{Name: "Bad", URL: "socks5://127.0.0.1"},
			wantErrIs: entity.ErrValidationProxyURL,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ctrl := gomock.NewController(t)
			repo := NewMockproxiesRepo(ctrl)
			fleet := NewMockfleetService(ctrl)

			if tc.setup != nil {
				tc.setup(repo, fleet)
			}

			gotID, err := New(repo, fleet).Save(context.Background(), tc.in)
			if tc.wantErrIs != nil {
				require.ErrorIs(t, err, tc.wantErrIs)
				return
			}

			require.NoError(t, err)
			require.Equal(t, tc.wantID, gotID)
		})
	}
}

func TestService_Delete(t *testing.T) {
	t.Parallel()

	ctrl := gomock.NewController(t)
	repo := NewMockproxiesRepo(ctrl)
	fleet := NewMockfleetService(ctrl)

	repo.EXPECT().Delete(gomock.Any(), int64(5)).Return(nil)
	fleet.EXPECT().InvalidateObservations()

	require.NoError(t, New(repo, fleet).Delete(context.Background(), 5))
}
