package sub

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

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
