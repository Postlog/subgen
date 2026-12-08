package render

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/postlog/subgen/internal/mihomo"
	"github.com/postlog/subgen/internal/utils"
)

func TestRenderAuthoredProvider(t *testing.T) {
	tt := []struct {
		name     string
		matchers []mihomo.RoutingRule
		want     string
	}{
		{name: "empty", want: ""},
		{
			name: "success.leaf_no_resolve_and_logical",
			matchers: []mihomo.RoutingRule{
				{Type: mihomo.RuleDomainKeyword, Value: utils.Ptr("ads")},
				{Type: mihomo.RuleIPCIDR, Value: utils.Ptr("10.0.0.0/8"), NoResolve: utils.Ptr(true)},
				{Type: mihomo.RuleAnd, Children: []mihomo.RoutingRule{
					{Type: mihomo.RuleNetwork, Value: utils.Ptr("udp")},
					{Type: mihomo.RuleOr, Children: []mihomo.RoutingRule{
						{Type: mihomo.RuleDstPort, Value: utils.Ptr("53")},
						{Type: mihomo.RuleIPCIDR, Value: utils.Ptr("192.168.0.0/16"), NoResolve: utils.Ptr(true)},
					}},
				}},
			},
			want: "DOMAIN-KEYWORD,ads\nIP-CIDR,10.0.0.0/8,no-resolve\nAND,((NETWORK,udp),(OR,((DST-PORT,53),(IP-CIDR,192.168.0.0/16,no-resolve))))\n",
		},
	}

	t.Parallel()

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, string(RenderAuthoredProvider(tc.matchers)))
		})
	}
}
