package proxies_get

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/oas"
)

func TestHandler_ProxiesGet(t *testing.T) {
	t.Parallel()

	ctrl := gomock.NewController(t)
	svc := NewMockproxiesService(ctrl)
	nodes := NewMocknodesRepo(ctrl)

	svc.EXPECT().List(gomock.Any()).Return([]entity.OutboundProxy{
		{
			ID:            1,
			Name:          "RU1",
			URL:           "socks5://user:secret@172.18.0.1:10898",
			Enabled:       true,
			NodeIDs:       []int64{2},
			RuleProviders: []entity.RuleProviderTarget{{ConfigID: 1, Name: "ru"}},
		},
	}, nil)
	nodes.EXPECT().List(gomock.Any()).Return([]entity.Node{
		{ID: 2, Name: "NL1", PanelBaseURL: "https://nl1.example:61001"},
	}, nil)
	svc.EXPECT().ListMirroredProviders(gomock.Any()).Return([]entity.MirroredProviderOption{
		{ConfigID: 1, Name: "ru", URL: "https://example.com/ru.mrs"},
	}, nil)

	res, err := New(svc, nodes).ProxiesGet(context.Background())
	require.NoError(t, err)

	ok, cast := res.(*oas.ProxiesGetOK)
	require.True(t, cast)
	require.Len(t, ok.Proxies, 1)
	require.Equal(t, "socks5://172.18.0.1:10898", ok.Proxies[0].URL)
	require.Equal(t, "user", ok.Proxies[0].Username.Value)
	require.True(t, ok.Proxies[0].HasPassword)
	require.Equal(t, "socks5://user:•••••@172.18.0.1:10898", ok.Proxies[0].RedactedUrl)
	require.Equal(t, []int64{2}, ok.Proxies[0].NodeIds)
	require.Len(t, ok.Nodes, 1)
	require.Len(t, ok.MirroredProviders, 1)
	require.Equal(t, "All (base)", ok.MirroredProviders[0].ConfigLabel)
}
