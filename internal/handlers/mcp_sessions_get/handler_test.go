package mcp_sessions_get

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

func TestHandler_McpSessionsGet(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		setupSvc func(m *MockoauthService)
		wantLen  int
		wantErr  bool
	}{
		{
			name: "returns_sessions",
			setupSvc: func(m *MockoauthService) {
				m.EXPECT().ListSessions(gomock.Any()).Return([]entity.OAuthSession{
					{
						FamilyID:        "fam-1",
						ClientID:        "cid-1",
						ClientName:      "Claude Code",
						Scope:           "mcp:read",
						CreatedAt:       100,
						ExpiresAt:       200,
						FamilyExpiresAt: 300,
					},
				}, nil)
			},
			wantLen: 1,
		},
		{
			name: "service_error",
			setupSvc: func(m *MockoauthService) {
				m.EXPECT().ListSessions(gomock.Any()).Return(nil, errors.New("db down"))
			},
			wantErr: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ctrl := gomock.NewController(t)
			h := New(buildOAuthServiceMock(ctrl, tc.setupSvc))

			res, err := h.McpSessionsGet(t.Context())
			if tc.wantErr {
				require.Error(t, err)
				return
			}

			require.NoError(t, err)

			okRes, ok := res.(*oas.McpSessionsGetOK)
			require.True(t, ok)
			assert.Len(t, okRes.Sessions, tc.wantLen)
		})
	}
}
