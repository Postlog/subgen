//go:build apitest

package sub_test

import (
	"net/http"

	"gopkg.in/yaml.v3"

	"github.com/postlog/subgen/apitest/api"
)

// TestAuthoredRuleProviderLive verifies end-to-end authored rule-provider delivery:
// saving an authored provider, rendering GET /sub/mihomo/{token}, fetching the exact URL
// emitted under rule-providers.<name>.url, receiving live edits without re-fetching /sub,
// and rejecting requests for external provider names with 404.
func (s *SubPanelSuite) TestAuthoredRuleProviderLive() {
	s.T().Cleanup(func() { _, _ = s.API().SaveConfig(api.Config{}) })

	idx := 0
	cfg := api.Config{
		BaseYAML: "mode: rule\n",
		Providers: []api.ConfigProvider{
			{
				Name:     "my-own",
				Source:   "authored",
				Interval: 1800,
				Matchers: []api.ConfigMatcher{
					{Type: "DOMAIN-SUFFIX", Value: "ads.example"},
					{Type: "IP-CIDR", Value: "10.0.0.0/8", NoResolve: true},
					{Type: "AND", Children: []api.ConfigMatcher{
						{Type: "NETWORK", Value: "UDP"},
						{Type: "DST-PORT", Value: "443"},
					}},
				},
			},
			{
				Name:     "ext-only",
				Source:   "external",
				Behavior: "domain",
				Format:   "mrs",
				URL:      "https://example.com/ext.mrs",
				Interval: 86400,
			},
		},
		Rules: []api.ConfigRule{
			{Type: "RULE-SET", ProviderIdx: &idx, Target: api.ConfigRef{Kind: "reject"}},
			{Type: "MATCH", Target: api.ConfigRef{Kind: "direct"}},
		},
	}

	saveRes, err := s.API().SaveConfig(cfg)
	s.Require().NoError(err)
	s.Require().True(saveRes.OK, "save authored provider config: %s", saveRes.Message())

	name := s.UniqueName("au")
	createRes, err := s.API().CreateUser(name, []int64{s.InboundID("N1", "smart")})
	s.Require().NoError(err)
	s.Require().True(createRes.OK, "provision user: %s", createRes.Message())

	u, err := s.API().MustFindUser(name)
	s.Require().NoError(err)
	s.T().Cleanup(func() { _, _ = s.API().DeleteUser(u.ID) })

	subURL := u.Sub.SubURL()
	subResp, err := s.API().GetURL(subURL)
	s.Require().NoError(err)
	s.Require().Equal(http.StatusOK, subResp.Status)

	var rendered struct {
		RuleProviders map[string]struct {
			Behavior string `yaml:"behavior"`
			Format   string `yaml:"format"`
			URL      string `yaml:"url"`
		} `yaml:"rule-providers"`
	}
	s.Require().NoError(yaml.Unmarshal(subResp.Body, &rendered))

	ownEntry, ok := rendered.RuleProviders["my-own"]
	s.Require().True(ok, "rendered YAML must include authored rule-provider")
	s.Equal("classical", ownEntry.Behavior)
	s.Equal("text", ownEntry.Format)
	s.Require().NotEmpty(ownEntry.URL)

	// Fetch the exact URL emitted in the subscription YAML.
	ruleResp, err := s.API().GetURL(ownEntry.URL)
	s.Require().NoError(err)
	s.Require().Equal(http.StatusOK, ruleResp.Status, "GET %s", ownEntry.URL)
	s.Equal("nosniff", ruleResp.Headers.Get("X-Content-Type-Options"))
	s.Equal("DOMAIN-SUFFIX,ads.example\nIP-CIDR,10.0.0.0/8,no-resolve\nAND,((NETWORK,UDP),(DST-PORT,443))\n", string(ruleResp.Body))

	// Update the authored list and verify the live provider URL reflects it immediately
	// without re-pulling the main subscription profile.
	cfg.Providers[0].Matchers = []api.ConfigMatcher{
		{Type: "DOMAIN-KEYWORD", Value: "updated"},
	}
	saveRes, err = s.API().SaveConfig(cfg)
	s.Require().NoError(err)
	s.Require().True(saveRes.OK)

	liveResp, err := s.API().GetURL(ownEntry.URL)
	s.Require().NoError(err)
	s.Require().Equal(http.StatusOK, liveResp.Status)
	s.Equal("DOMAIN-KEYWORD,updated\n", string(liveResp.Body))

	// External providers are never served by the authored rules endpoint.
	extResp, err := s.API().GetURL(subURL + "/rules/ext-only")
	s.Require().NoError(err)
	s.Equal(http.StatusNotFound, extResp.Status)
}
