//go:build apitest

package config_test

import (
	"github.com/postlog/subgen/apitest/api"
	configSaveHandler "github.com/postlog/subgen/internal/handlers/config_save"
)

// Corner cases considered for POST /admin/api/config/mihomo/save. Validation is ordered
// (base YAML → groups → rules → providers → RULE-SET refs) and short-circuits, so each
// rejected case is built to PASS every earlier check and trip exactly the one under
// test, and asserts the EXACT message:
//   - happy.round_trip       — a small valid config saves and reads back identically.
//   - happy.logical_round_trip — an OR rule with nested rule-sets and no-resolve round-trips intact.
//   - happy.multiple_match_pass_udp — non-last MATCH + PASS group + BlockUnsupportedUDP round-trips intact.
//   - err.match_child         — a MATCH nested inside a logical rule → "MATCH cannot be used as a nested rule".
//   - err.sub_rules_in_base   — base YAML carrying `sub-rules:` → "Remove the generated sections".
//   - err.rule_value_required — a non-MATCH rule with no value → "has no value".
//   - err.group_no_members    — a proxy-group with no members → "Empty proxy-group".
//   - err.group_name_taken    — two groups with the same name → "...already exists".
//   - err.group_cycle         — A→B and B→A by index → "cyclic reference".
//   - err.group_ref_range     — a rule target group index out of range → "non-existent group".
//   - err.provider_nameless   — a provider with an empty name → "Enter a rule-provider name".
//   - err.provider_dup_name   — two valid providers sharing a name → "...already exists" (DB UNIQUE).
//   - err.ruleset_unknown     — a RULE-SET with an out-of-range provider index → "RULE-SET references...".
//   - err.generated_key       — base YAML carrying `proxies:` → "Remove the generated sections".
//   - err.base_yaml_invalid   — unparseable base YAML → "Invalid YAML".
//   - err.malformed_json      — a non-JSON body → MsgBadRequest.

// TestSaveRoundTrip covers the happy path: a fresh store accepts a valid config and
// reads it back intact.
func (s *ConfigSuite) TestSaveRoundTrip() {
	idx := 0
	want := api.Config{
		HideGlobal: true,
		BaseYAML:   "mode: rule\n",
		Providers: []api.ConfigProvider{
			{Name: "ads", Behavior: "domain", Format: "yaml", URL: "https://example.com/ads.yaml", Interval: 86400},
		},
		Rules: []api.ConfigRule{
			// RULE-SET references the provider by index 0 (no value).
			{Type: "RULE-SET", ProviderIdx: &idx, Target: api.ConfigRef{Kind: "direct"}},
			{Type: "MATCH", Target: api.ConfigRef{Kind: "direct"}},
		},
	}

	res, err := s.api.SaveConfig(want)
	s.Require().NoError(err)
	s.Require().True(res.OK, "valid config must save: %s", res.Message())
	s.Equal(configSaveHandler.MsgSaved, res.Msg)

	got, err := s.api.ReadConfig()
	s.Require().NoError(err)
	s.Equal("mode: rule\n", got.BaseYAML)
	s.True(got.HideGlobal)

	s.Require().Len(got.Providers, 1)
	s.Equal("ads", got.Providers[0].Name)

	s.Require().Len(got.Rules, 2)
	// RULE-SET round-trips with an empty value and providerIdx pointing back at "ads".
	s.Equal("RULE-SET", got.Rules[0].Type)
	s.Empty(got.Rules[0].Value)
	s.Require().NotNil(got.Rules[0].ProviderIdx)
	s.Equal(0, *got.Rules[0].ProviderIdx)
	s.Equal("MATCH", got.Rules[1].Type)
	s.Equal("direct", got.Rules[1].Target.Kind)

	// Reset the store back to empty so the populated config doesn't leak into the
	// read/empty test ordering (suite shares one store).
	s.T().Cleanup(func() { _, _ = s.api.SaveConfig(api.Config{}) })
}

// TestSaveLogicalRoundTrip checks matcher options and provider references on nested rules.
func (s *ConfigSuite) TestSaveLogicalRoundTrip() {
	domain, ip := 0, 1
	want := api.Config{
		BaseYAML: "mode: rule\n",
		Providers: []api.ConfigProvider{
			{Name: "domain", Behavior: "domain", Format: "mrs", URL: "https://example.com/domain.mrs", Interval: 3600},
			{Name: "ip", Behavior: "ipcidr", Format: "mrs", URL: "https://example.com/ip.mrs", Interval: 3600},
		},
		Rules: []api.ConfigRule{
			{Type: "OR", Target: api.ConfigRef{Kind: "direct"}, Children: []api.ConfigChild{
				{Type: "RULE-SET", ProviderIdx: &domain},
				{Type: "RULE-SET", ProviderIdx: &ip, NoResolve: true},
			}},
			{Type: "MATCH", Target: api.ConfigRef{Kind: "reject"}},
		},
	}

	res, err := s.api.SaveConfig(want)
	s.Require().NoError(err)
	s.Require().True(res.OK, "valid logical config must save: %s", res.Message())
	s.T().Cleanup(func() { _, _ = s.api.SaveConfig(api.Config{}) })

	got, err := s.api.ReadConfig()
	s.Require().NoError(err)
	s.Equal(want.Rules, got.Rules)
}

func (s *ConfigSuite) TestSaveMultipleMatchAndPassUDPGuard() {
	idxPass, idxToggle, idxDefault := 0, 1, 2
	cfg := api.Config{
		BlockUnsupportedUDP: true,
		Groups: []api.ConfigGroup{
			{Name: "PassHelper", Type: "select", Members: []api.ConfigRef{{Kind: "pass"}}},
			{Name: "AllThroughWork", Type: "select", Members: []api.ConfigRef{
				{Kind: "group", GroupIdx: &idxPass},
				{Kind: "direct"},
			}},
			{Name: "Default", Type: "select", Members: []api.ConfigRef{{Kind: "direct"}}},
		},
		Rules: []api.ConfigRule{
			{Type: "MATCH", Target: api.ConfigRef{Kind: "group", GroupIdx: &idxToggle}},
			{Type: "DOMAIN-SUFFIX", Value: "example.com", Target: api.ConfigRef{Kind: "group", GroupIdx: &idxDefault}},
			{Type: "MATCH", Target: api.ConfigRef{Kind: "group", GroupIdx: &idxDefault}},
		},
	}

	res, err := s.api.SaveConfig(cfg)
	s.Require().NoError(err)
	s.Require().True(res.OK, "multiple MATCH + PASS group + BlockUnsupportedUDP must save: %s", res.Message())
	s.T().Cleanup(func() { _, _ = s.api.SaveConfig(api.Config{}) })

	got, err := s.api.ReadConfig()
	s.Require().NoError(err)
	s.True(got.BlockUnsupportedUDP)
	s.Len(got.Rules, 3)
	s.Equal("MATCH", got.Rules[0].Type)
	s.Equal("MATCH", got.Rules[2].Type)
}

// TestSaveValidation covers every rejected save with its exact friendly message.
func (s *ConfigSuite) TestSaveValidation() {
	s.Run("match_child", func() {
		s.saveRejected(api.Config{Rules: []api.ConfigRule{
			{
				Type:     "NOT",
				Target:   api.ConfigRef{Kind: "direct"},
				Children: []api.ConfigChild{{Type: "MATCH"}},
			},
		}}, configSaveHandler.MsgMatchChild)
	})

	s.Run("rule_value_required", func() {
		// A non-MATCH rule with an empty value.
		s.saveRejected(api.Config{Rules: []api.ConfigRule{
			{Type: "DOMAIN-SUFFIX", Value: "", Target: api.ConfigRef{Kind: "direct"}},
		}}, configSaveHandler.MsgRuleValueReq)
	})

	s.Run("group_no_members", func() {
		s.saveRejected(api.Config{Groups: []api.ConfigGroup{
			{Name: "G", Type: "select"}, // no members
		}}, configSaveHandler.MsgGroupNoMembers)
	})

	s.Run("group_name_taken", func() {
		s.saveRejected(api.Config{Groups: []api.ConfigGroup{
			{Name: "DUP", Type: "select", Members: []api.ConfigRef{{Kind: "direct"}}},
			{Name: "DUP", Type: "select", Members: []api.ConfigRef{{Kind: "reject"}}},
		}}, configSaveHandler.MsgGroupNameTaken)
	})

	s.Run("group_cycle", func() {
		// Group 0 → group 1, group 1 → group 0 (by index).
		s.saveRejected(api.Config{Groups: []api.ConfigGroup{
			{Name: "A", Type: "select", Members: []api.ConfigRef{groupRef(1)}},
			{Name: "B", Type: "select", Members: []api.ConfigRef{groupRef(0)}},
		}}, configSaveHandler.MsgGroupCycle)
	})

	s.Run("group_ref_range", func() {
		// A rule whose target points at group index 5, but there are no groups.
		s.saveRejected(api.Config{Rules: []api.ConfigRule{
			{Type: "DOMAIN-SUFFIX", Value: "x.com", Target: groupRef(5)},
		}}, configSaveHandler.MsgGroupRefRange)
	})

	s.Run("provider_nameless", func() {
		s.saveRejected(api.Config{Providers: []api.ConfigProvider{
			{Name: "", Behavior: "domain", Format: "yaml", URL: "https://example.com/x.yaml"},
		}}, configSaveHandler.MsgProviderNameEmpty)
	})

	s.Run("provider_dup_name", func() {
		// Both fully valid → pass mihomo validation; the DB UNIQUE rejects the duplicate.
		s.saveRejected(api.Config{Providers: []api.ConfigProvider{
			{Name: "same", Behavior: "domain", Format: "yaml", URL: "https://example.com/a.yaml", Interval: 3600},
			{Name: "same", Behavior: "domain", Format: "yaml", URL: "https://example.com/b.yaml", Interval: 3600},
		}}, configSaveHandler.MsgProviderNameTaken)
	})

	s.Run("provider_interval_invalid", func() {
		s.saveRejected(api.Config{Providers: []api.ConfigProvider{
			{Name: "badttl", Behavior: "domain", Format: "yaml", URL: "https://example.com/a.yaml", Interval: 0},
		}}, configSaveHandler.MsgProviderIntervalInvalid)
	})

	s.Run("group_url_invalid", func() {
		s.saveRejected(api.Config{Groups: []api.ConfigGroup{
			{Name: "FAST", Type: "url-test", URL: "not-a-url", Members: []api.ConfigRef{{Kind: "direct"}}},
		}}, configSaveHandler.MsgGroupURLInvalid)
	})

	s.Run("rule_value_bad_cidr", func() {
		s.saveRejected(api.Config{Rules: []api.ConfigRule{
			{Type: "IP-CIDR", Value: "not-a-cidr", Target: api.ConfigRef{Kind: "direct"}},
		}}, configSaveHandler.MsgRuleValueInvalid)
	})

	s.Run("ruleset_unknown_provider", func() {
		// A RULE-SET pointing at provider index 0 when no providers are defined.
		zero := 0
		s.saveRejected(api.Config{Rules: []api.ConfigRule{
			{Type: "RULE-SET", ProviderIdx: &zero, Target: api.ConfigRef{Kind: "direct"}},
		}}, configSaveHandler.MsgRuleSetUnknownProv)
	})

	s.Run("generated_key_in_base", func() {
		s.saveRejected(api.Config{BaseYAML: "proxies:\n  - {name: x}\n"}, configSaveHandler.MsgGeneratedKey)
	})

	s.Run("sub_rules_in_base", func() {
		// sub-rules is a generated/reserved section — the operator can't set it in base YAML.
		s.saveRejected(api.Config{BaseYAML: "sub-rules: {}\n"}, configSaveHandler.MsgGeneratedKey)
	})

	s.Run("base_yaml_invalid", func() {
		// Unparseable YAML (a bare unterminated flow mapping).
		s.saveRejected(api.Config{BaseYAML: "mode: [rule\n"}, configSaveHandler.MsgBaseYAMLInvalid)
	})

	s.Run("malformed_json", func() {
		res, err := s.api.SaveConfigRaw([]byte("{not json"))
		s.Require().NoError(err)
		s.False(res.OK)
		s.Equal(api.MsgBadRequest, res.Err)
	})
}

// groupRef builds a wire group reference at the given array index.
func groupRef(idx int) api.ConfigRef { return api.ConfigRef{Kind: "group", GroupIdx: &idx} }
