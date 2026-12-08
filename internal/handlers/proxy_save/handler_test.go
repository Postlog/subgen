package proxy_save

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/oas"
)

func TestHandler_ProxySave(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		req        *oas.ProxySaveReq
		composeErr error
		svcErr     error
		wantType   any
	}{
		{
			name: "success.create",
			req: &oas.ProxySaveReq{
				Name:          "RU1",
				URL:           "socks5://172.18.0.1:10898",
				Enabled:       true,
				NodeIds:       []int64{1},
				RuleProviders: []oas.ProxySaveReqRuleProvidersItem{{ConfigId: 1, Name: "ru"}},
			},
			wantType: &oas.MessageResponse{},
		},
		{
			name:     "error.bad_url",
			req:      &oas.ProxySaveReq{Name: "RU1", URL: "bad", Enabled: true, NodeIds: []int64{}, RuleProviders: []oas.ProxySaveReqRuleProvidersItem{}},
			svcErr:   entity.ErrValidationProxyURL,
			wantType: &oas.ProxySaveBadRequest{},
		},
		{
			name:     "error.bad_target",
			req:      &oas.ProxySaveReq{Name: "RU1", URL: "socks5://127.0.0.1:1080", Enabled: true, NodeIds: []int64{999}, RuleProviders: []oas.ProxySaveReqRuleProvidersItem{}},
			svcErr:   entity.ErrValidationProxyTarget,
			wantType: &oas.ProxySaveBadRequest{},
		},
		{
			name:       "error.password_required",
			req:        &oas.ProxySaveReq{ID: oas.NewOptInt64(3), Name: "RU1", URL: "socks5://other:1080", Enabled: true, NodeIds: []int64{}, RuleProviders: []oas.ProxySaveReqRuleProvidersItem{}},
			composeErr: entity.ErrValidationProxyPasswordRequired,
			wantType:   &oas.ProxySaveBadRequest{},
		},
		{
			name:     "error.conflict",
			req:      &oas.ProxySaveReq{Name: "RU1", URL: "socks5://127.0.0.1:1080", Enabled: true, NodeIds: []int64{}, RuleProviders: []oas.ProxySaveReqRuleProvidersItem{}},
			svcErr:   entity.ErrProxyNameTaken,
			wantType: &oas.ProxySaveConflict{},
		},
		{
			name:     "error.not_found",
			req:      &oas.ProxySaveReq{ID: oas.NewOptInt64(99), Name: "RU1", URL: "socks5://127.0.0.1:1080", Enabled: true, NodeIds: []int64{}, RuleProviders: []oas.ProxySaveReqRuleProvidersItem{}},
			svcErr:   entity.ErrProxyNotFound,
			wantType: &oas.ProxySaveNotFound{},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ctrl := gomock.NewController(t)
			svc := NewMockproxiesService(ctrl)
			svc.EXPECT().ComposeURLForProxy(gomock.Any(), tc.req.ID.Or(0), tc.req.URL, tc.req.Username.Or(""), tc.req.Password.Or(""), gomock.Any()).Return(tc.req.URL, tc.composeErr)

			if tc.composeErr == nil {
				svc.EXPECT().Save(gomock.Any(), gomock.Any()).Return(int64(1), tc.svcErr)
			}

			res, err := New(svc).ProxySave(context.Background(), tc.req)
			require.NoError(t, err)
			require.IsType(t, tc.wantType, res)
		})
	}
}
