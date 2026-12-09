package sub

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"gopkg.in/yaml.v3"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/mihomo"
	"github.com/postlog/subgen/internal/utils"
)

func TestMihomoRenderer_RenderRuleProvider(t *testing.T) {
	internalErr := errors.New("db down")

	tt := []struct {
		name         string
		providerName string

		buildRoutingMock func(m *MockroutingRepo)

		wantBody  []byte
		wantFound bool
		err       error
	}{
		{
			name:         "notfound.missing_or_external",
			providerName: "missing",
			buildRoutingMock: func(m *MockroutingRepo) {
				m.EXPECT().AuthoredRuleProviderMatchers(gomock.Any(), int64(5), "missing").Return(nil, false, nil)
			},
		},
		{
			name:         "success.authored",
			providerName: "own",
			buildRoutingMock: func(m *MockroutingRepo) {
				m.EXPECT().AuthoredRuleProviderMatchers(gomock.Any(), int64(5), "own").Return([]mihomo.RoutingRule{
					{Type: mihomo.RuleDomainSuffix, Value: utils.Ptr("example.com")},
					{Type: mihomo.RuleIPCIDR, Value: utils.Ptr("10.0.0.0/8"), NoResolve: utils.Ptr(true)},
				}, true, nil)
			},
			wantBody:  []byte("DOMAIN-SUFFIX,example.com\nIP-CIDR,10.0.0.0/8,no-resolve\n"),
			wantFound: true,
		},
		{
			name:         "error.repo_failed",
			providerName: "own",
			buildRoutingMock: func(m *MockroutingRepo) {
				m.EXPECT().AuthoredRuleProviderMatchers(gomock.Any(), int64(5), "own").Return(nil, false, internalErr)
			},
			err: internalErr,
		},
	}

	t.Parallel()

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)

			routing := NewMockroutingRepo(ctrl)
			if tc.buildRoutingMock != nil {
				tc.buildRoutingMock(routing)
			}

			body, found, err := NewMihomoRenderer(routing, "https://sub.example").
				RenderRuleProvider(context.Background(), 5, tc.providerName)

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.wantFound, found)
			assert.Equal(t, tc.wantBody, body)
		})
	}
}

func TestMihomoRenderer_RenderProxies(t *testing.T) {
	internalErr := errors.New("db down")
	subscriber := &entity.Subscriber{
		SubID: "s1",
		Proxies: []entity.Proxy{
			{Name: "RU1", InboundID: 10, VLESS: &entity.VLESSProxy{Server: "ru1.example", Port: 443, Network: "tcp"}},
		},
	}

	tt := []struct {
		name             string
		buildRoutingMock func(m *MockroutingRepo)
		loadErr          error
		wantLoadCalls    int
		wantNames        []string
		err              error
	}{
		{
			name: "success.no_aliases",
			buildRoutingMock: func(m *MockroutingRepo) {
				m.EXPECT().EffectiveInboundAliases(gomock.Any(), int64(5)).Return(map[int64]string{}, nil)
			},
			wantLoadCalls: 1,
			wantNames:     []string{"RU1"},
		},
		{
			name: "success.with_alias",
			buildRoutingMock: func(m *MockroutingRepo) {
				m.EXPECT().EffectiveInboundAliases(gomock.Any(), int64(5)).Return(map[int64]string{10: "Moscow"}, nil)
			},
			wantLoadCalls: 1,
			wantNames:     []string{"Moscow"},
		},
		{
			name: "error.repo_failed",
			buildRoutingMock: func(m *MockroutingRepo) {
				m.EXPECT().EffectiveInboundAliases(gomock.Any(), int64(5)).Return(nil, internalErr)
			},
			wantLoadCalls: 0,
			err:           internalErr,
		},
		{
			name: "error.load_sub_failed",
			buildRoutingMock: func(m *MockroutingRepo) {
				m.EXPECT().EffectiveInboundAliases(gomock.Any(), int64(5)).Return(map[int64]string{}, nil)
			},
			loadErr:       internalErr,
			wantLoadCalls: 1,
			err:           internalErr,
		},
	}

	t.Parallel()

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)

			routing := NewMockroutingRepo(ctrl)
			if tc.buildRoutingMock != nil {
				tc.buildRoutingMock(routing)
			}

			loadCalls := 0
			loadSub := func() (*entity.Subscriber, error) {
				loadCalls++

				if tc.loadErr != nil {
					return nil, tc.loadErr
				}

				return subscriber, nil
			}

			body, err := NewMihomoRenderer(routing, "https://sub.example").
				RenderProxies(context.Background(), 5, loadSub)

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.wantLoadCalls, loadCalls)

			if tc.err != nil {
				return
			}

			var doc struct {
				Proxies []struct {
					Name string `yaml:"name"`
				} `yaml:"proxies"`
			}
			require.NoError(t, yaml.Unmarshal(body, &doc))

			names := make([]string, 0, len(doc.Proxies))
			for _, p := range doc.Proxies {
				names = append(names, p.Name)
			}

			assert.Equal(t, tc.wantNames, names)
		})
	}
}

func TestMihomoRenderer_RenderGroupProxies(t *testing.T) {
	subscriber := &entity.Subscriber{
		SubID: "s1",
		Proxies: []entity.Proxy{
			{Name: "RU1", InboundID: 10, VLESS: &entity.VLESSProxy{Server: "ru1.example", Port: 443, Network: "tcp"}},
			{Name: "NL1", InboundID: 20, VLESS: &entity.VLESSProxy{Server: "nl1.example", Port: 443, Network: "tcp"}},
		},
	}

	tt := []struct {
		name             string
		groupName        string
		buildRoutingMock func(m *MockroutingRepo)
		wantLoadCalls    int
		wantFound        bool
		wantNames        []string
	}{
		{
			name:      "notfound.skips_load_sub",
			groupName: "Missing",
			buildRoutingMock: func(m *MockroutingRepo) {
				m.EXPECT().GroupForProxies(gomock.Any(), int64(5), "Missing").Return(mihomo.ProxyGroup{}, nil, false, nil)
			},
			wantLoadCalls: 0,
		},
		{
			name:      "success.ordered_and_aliased",
			groupName: "Auto",
			buildRoutingMock: func(m *MockroutingRepo) {
				m.EXPECT().GroupForProxies(gomock.Any(), int64(5), "Auto").Return(mihomo.ProxyGroup{
					ID: 1, Name: "Auto", Members: []mihomo.PolicyRef{
						{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr[int64](20)},
						{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr[int64](10), Alias: "Moscow Member"},
					},
				}, map[int64]string{20: "Amsterdam"}, true, nil)
			},
			wantLoadCalls: 1,
			wantFound:     true,
			wantNames:     []string{"Amsterdam", "Moscow Member"},
		},
	}

	t.Parallel()

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)

			routing := NewMockroutingRepo(ctrl)
			if tc.buildRoutingMock != nil {
				tc.buildRoutingMock(routing)
			}

			loadCalls := 0
			loadSub := func() (*entity.Subscriber, error) {
				loadCalls++
				return subscriber, nil
			}

			body, found, err := NewMihomoRenderer(routing, "https://sub.example").
				RenderGroupProxies(context.Background(), 5, tc.groupName, loadSub)

			require.NoError(t, err)
			assert.Equal(t, tc.wantLoadCalls, loadCalls)
			require.Equal(t, tc.wantFound, found)

			if !tc.wantFound {
				return
			}

			var doc struct {
				Proxies []struct {
					Name string `yaml:"name"`
				} `yaml:"proxies"`
			}
			require.NoError(t, yaml.Unmarshal(body, &doc))

			names := make([]string, 0, len(doc.Proxies))
			for _, p := range doc.Proxies {
				names = append(names, p.Name)
			}

			assert.Equal(t, tc.wantNames, names)
		})
	}
}

func TestMihomoRenderer_RenderInboundProxy(t *testing.T) {
	subscriber := &entity.Subscriber{
		SubID: "s1",
		Proxies: []entity.Proxy{
			{Name: "RU1", InboundID: 10, VLESS: &entity.VLESSProxy{Server: "ru1.example", Port: 443, Network: "tcp"}},
		},
	}

	tt := []struct {
		name             string
		inboundID        int64
		buildRoutingMock func(m *MockroutingRepo)
		wantLoadCalls    int
		wantFound        bool
		wantNames        []string
	}{
		{
			name:      "notfound.unreferenced_skips_load_sub",
			inboundID: 99,
			buildRoutingMock: func(m *MockroutingRepo) {
				m.EXPECT().HasInboundProxyProvider(gomock.Any(), int64(5), int64(99)).Return(false, nil)
			},
			wantLoadCalls: 0,
		},
		{
			name:      "success.referenced_uses_internal_proxy_name",
			inboundID: 10,
			buildRoutingMock: func(m *MockroutingRepo) {
				m.EXPECT().HasInboundProxyProvider(gomock.Any(), int64(5), int64(10)).Return(true, nil)
			},
			wantLoadCalls: 1,
			wantFound:     true,
			wantNames:     []string{"__subgen_inbound_10__"},
		},
	}

	t.Parallel()

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)

			routing := NewMockroutingRepo(ctrl)
			if tc.buildRoutingMock != nil {
				tc.buildRoutingMock(routing)
			}

			loadCalls := 0
			loadSub := func() (*entity.Subscriber, error) {
				loadCalls++
				return subscriber, nil
			}

			body, found, err := NewMihomoRenderer(routing, "https://sub.example").
				RenderInboundProxy(context.Background(), 5, tc.inboundID, loadSub)

			require.NoError(t, err)
			assert.Equal(t, tc.wantLoadCalls, loadCalls)
			require.Equal(t, tc.wantFound, found)

			if !tc.wantFound {
				return
			}

			var doc struct {
				Proxies []struct {
					Name string `yaml:"name"`
				} `yaml:"proxies"`
			}
			require.NoError(t, yaml.Unmarshal(body, &doc))

			names := make([]string, 0, len(doc.Proxies))
			for _, p := range doc.Proxies {
				names = append(names, p.Name)
			}

			assert.Equal(t, tc.wantNames, names)
		})
	}
}
