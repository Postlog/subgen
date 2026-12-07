package system

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/postlog/subgen/internal/entity"
)

func buildStatusRepoMock(ctrl *gomock.Controller, setup func(m *MockstatusRepo)) *MockstatusRepo {
	m := NewMockstatusRepo(ctrl)
	if setup != nil {
		setup(m)
	}

	return m
}

func TestTools_GetStatus(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		setupRepo func(m *MockstatusRepo)
		want      GetStatusOutput
		wantErr   bool
	}{
		{
			name: "success",
			setupRepo: func(m *MockstatusRepo) {
				m.EXPECT().Summary(gomock.Any()).Return(entity.ServiceStatus{
					NodesCount:            2,
					InboundsCount:         4,
					UsersCount:            15,
					CustomConfigsCount:    1,
					MirroredProviders:     3,
					MirrorCatalogRevision: 7,
					BaseMihomoRevision:    12,
					LastMigration:         "0021-mcp-oauth.sql",
				}, nil)
			},
			want: GetStatusOutput{
				Status:         "ok",
				PublicBase:     "https://sub.example.com",
				TLSEnabled:     true,
				SupportedKinds: []string{"mihomo"},
				Counts: StatusCounts{
					Nodes:             2,
					Inbounds:          4,
					Users:             15,
					CustomConfigs:     1,
					MirroredProviders: 3,
				},
				MirrorCatalogRevision: 7,
				BaseMihomoRevision:    12,
				LastMigration:         "0021-mcp-oauth.sql",
			},
		},
		{
			name: "repo_error",
			setupRepo: func(m *MockstatusRepo) {
				m.EXPECT().Summary(gomock.Any()).Return(entity.ServiceStatus{}, errors.New("db closed"))
			},
			wantErr: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ctrl := gomock.NewController(t)
			repo := buildStatusRepoMock(ctrl, tc.setupRepo)
			tools := New(repo, "https://sub.example.com", true, []string{"mihomo"})

			_, got, err := tools.GetStatus(t.Context(), nil, GetStatusInput{})
			if tc.wantErr {
				require.Error(t, err)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}
