package mcp_session_revoke

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/oas"
)

func buildOAuthServiceMock(ctrl *gomock.Controller, setup func(m *MockoauthService)) *MockoauthService {
	m := NewMockoauthService(ctrl)
	if setup != nil {
		setup(m)
	}

	return m
}

func TestHandler_McpSessionRevoke(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		req      *oas.McpSessionRevokeReq
		setupSvc func(m *MockoauthService)
		wantType any
		wantErr  bool
	}{
		{
			name:     "neither_set_400",
			req:      &oas.McpSessionRevokeReq{},
			wantType: &oas.McpSessionRevokeBadRequest{},
		},
		{
			name: "both_set_400",
			req: &oas.McpSessionRevokeReq{
				FamilyId: oas.NewOptString("fam-1"),
				All:      oas.NewOptBool(true),
			},
			wantType: &oas.McpSessionRevokeBadRequest{},
		},
		{
			name: "revoke_one_ok",
			req:  &oas.McpSessionRevokeReq{FamilyId: oas.NewOptString("fam-1")},
			setupSvc: func(m *MockoauthService) {
				m.EXPECT().RevokeSession(gomock.Any(), "fam-1").Return(nil)
			},
			wantType: &oas.MessageResponse{},
		},
		{
			name: "revoke_one_not_found",
			req:  &oas.McpSessionRevokeReq{FamilyId: oas.NewOptString("fam-missing")},
			setupSvc: func(m *MockoauthService) {
				m.EXPECT().RevokeSession(gomock.Any(), "fam-missing").Return(entity.ErrOAuthSessionNotFound)
			},
			wantType: &oas.McpSessionRevokeNotFound{},
		},
		{
			name: "revoke_all_ok",
			req:  &oas.McpSessionRevokeReq{All: oas.NewOptBool(true)},
			setupSvc: func(m *MockoauthService) {
				m.EXPECT().RevokeAllSessions(gomock.Any()).Return(int64(3), nil)
			},
			wantType: &oas.MessageResponse{},
		},
		{
			name: "revoke_error_500",
			req:  &oas.McpSessionRevokeReq{All: oas.NewOptBool(true)},
			setupSvc: func(m *MockoauthService) {
				m.EXPECT().RevokeAllSessions(gomock.Any()).Return(int64(0), errors.New("db fail"))
			},
			wantErr: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ctrl := gomock.NewController(t)
			h := New(buildOAuthServiceMock(ctrl, tc.setupSvc))

			res, err := h.McpSessionRevoke(t.Context(), tc.req)
			if tc.wantErr {
				require.Error(t, err)
				return
			}

			require.NoError(t, err)
			assert.IsType(t, tc.wantType, res)
		})
	}
}
