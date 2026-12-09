package render

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/mihomo"
	"github.com/postlog/subgen/internal/utils"
)

// fixed UUIDs so the rendered proxies block is deterministic and can be asserted whole.
var (
	uuidNL2smart = uuid.MustParse("11111111-1111-1111-1111-111111111111")
	uuidNL2force = uuid.MustParse("22222222-2222-2222-2222-222222222222")
	uuidRU1force = uuid.MustParse("33333333-3333-3333-3333-333333333333")
)

// fullOptions: a "smart" wrapper (→DIRECT) and a "Connection" selector whose members
// are that group + two inbounds (10, 20). Rules: a GEOIP/no-resolve to DIRECT, a
// RULE-SET to inbound 30, a RULE-SET to inbound 999 (which the subscriber lacks → the
// rule is dropped), and MATCH→Connection. One mirrored rule-provider.
func fullOptions() Options {
	return Options{
		BaseYAML: "mode: rule\ndns:\n  enable: true\n  enhanced-mode: fake-ip\n",
		Groups: []mihomo.ProxyGroup{
			{ID: 1, Name: "smart", Type: mihomo.GroupSelect, Members: []mihomo.PolicyRef{{Kind: mihomo.PolicyDirect}}},
			{ID: 2, Name: "Connection", Type: mihomo.GroupSelect, Members: []mihomo.PolicyRef{
				{Kind: mihomo.PolicyGroup, GroupID: utils.Ptr[int64](1)},
				{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr[int64](10)},
				{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr[int64](20)},
			}},
		},
		Rules: []mihomo.RoutingRule{
			{Type: mihomo.RuleGeoIP, Value: utils.Ptr("private"), NoResolve: utils.Ptr(true), Target: &mihomo.PolicyRef{Kind: mihomo.PolicyDirect}},
			{Type: mihomo.RuleRuleSet, ProviderID: utils.Ptr[int64](7), Target: &mihomo.PolicyRef{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr[int64](30)}},
			// inbound 999: the subscriber lacks it → the rule is dropped (target unresolved).
			{Type: mihomo.RuleRuleSet, ProviderID: utils.Ptr[int64](7), Target: &mihomo.PolicyRef{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr[int64](999)}},
			{Type: mihomo.RuleMatch, Target: &mihomo.PolicyRef{Kind: mihomo.PolicyGroup, GroupID: utils.Ptr[int64](2)}},
		},
		Providers: []mihomo.RuleProvider{
			{ID: 7, Name: "allow", Behavior: "domain", Format: "mrs", Mirror: true, URL: "https://example/x.mrs", Interval: 86400},
		},
		PublicBase:      "https://ru1.example:2097",
		ConfigID:        42,
		Token:           "tok123",
		ProxiesInterval: 3600,
	}
}

func fullSub() *entity.Subscriber {
	return &entity.Subscriber{
		SubID: "abc",
		Proxies: []entity.Proxy{
			{Name: "smart-NL2", InboundID: 30, VLESS: &entity.VLESSProxy{
				Server: "nl2.example", Port: 35740, UUID: uuidNL2smart, Network: "tcp",
				Security: "reality", PublicKey: "PBK", ShortID: "sid", ServerName: "www.sony.com", Fingerprint: "chrome",
			}},
			{Name: "force-NL2", InboundID: 10, VLESS: &entity.VLESSProxy{
				Server: "nl2.example", Port: 35741, UUID: uuidNL2force, Network: "tcp",
				Security: "reality", PublicKey: "PBK", ShortID: "sid", ServerName: "www.sony.com",
			}},
			{Name: "force-RU1", InboundID: 20, VLESS: &entity.VLESSProxy{
				Server: "ru1.example", Port: 8443, UUID: uuidRU1force, Network: "tcp",
				Security: "tls", Flow: "xtls-rprx-vision", ALPN: []string{"http/1.1"},
			}},
		},
	}
}

// partialOptions: a "smart" wrapper (→DIRECT) and a "Conn" selector referencing that
// group + two inbounds (10, 20). Rules: a rule to inbound 30, a rule to inbound 20, and
// MATCH→Conn. No rule-providers.
func partialOptions() Options {
	return Options{
		BaseYAML: "mode: rule",
		Groups: []mihomo.ProxyGroup{
			{ID: 1, Name: "smart", Type: mihomo.GroupSelect, Members: []mihomo.PolicyRef{{Kind: mihomo.PolicyDirect}}},
			{ID: 2, Name: "Conn", Type: mihomo.GroupSelect, Members: []mihomo.PolicyRef{
				{Kind: mihomo.PolicyGroup, GroupID: utils.Ptr[int64](1)},
				{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr[int64](10)},
				{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr[int64](20)},
			}},
		},
		Rules: []mihomo.RoutingRule{
			{Type: mihomo.RuleDomainSuffix, Value: utils.Ptr("skip.example"), Target: &mihomo.PolicyRef{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr[int64](30)}},
			{Type: mihomo.RuleDomain, Value: utils.Ptr("x.com"), Target: &mihomo.PolicyRef{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr[int64](20)}},
			{Type: mihomo.RuleMatch, Target: &mihomo.PolicyRef{Kind: mihomo.PolicyGroup, GroupID: utils.Ptr[int64](2)}},
		},
		PublicBase:      "https://ru1.example:2097",
		Token:           "tok123",
		ProxiesInterval: 1800,
	}
}

func TestRender(t *testing.T) {
	tt := []struct {
		name string

		sub  *entity.Subscriber
		opts Options

		// wantYAML is the whole expected rendered doc (compared structurally, decoded);
		// empty when wantErr is set.
		wantYAML string
		wantErr  bool
	}{
		{
			name: "success.groups_rules_providers",
			sub:  fullSub(),
			opts: fullOptions(),
			wantYAML: `
mode: rule
dns:
  enable: true
  enhanced-mode: fake-ip
proxy-providers:
  group-Connection:
    type: http
    url: https://ru1.example:2097/sub/mihomo/tok123/proxies/groups/Connection
    path: ` + proxyProviderEntry("https://ru1.example:2097/sub/mihomo/tok123/proxies/groups/Connection", 3600, nil)["path"].(string) + `
    interval: 3600
  inbound-30:
    type: http
    url: https://ru1.example:2097/sub/mihomo/tok123/proxies/inbounds/30
    path: ` + proxyProviderEntry("https://ru1.example:2097/sub/mihomo/tok123/proxies/inbounds/30", 3600, nil)["path"].(string) + `
    interval: 3600
proxy-groups:
  - name: smart
    type: select
    proxies:
      - DIRECT
  - name: Connection
    type: select
    proxies:
      - smart
    use:
      - group-Connection
    exclude-filter: ^__subgen_empty__$
  - name: _inbound_30
    type: select
    hidden: true
    use:
      - inbound-30
    exclude-filter: ^__subgen_empty__$
    empty-fallback: REJECT
rules:
  - GEOIP,private,DIRECT,no-resolve
  - RULE-SET,allow,_inbound_30
  - MATCH,Connection
rule-providers:
  allow:
    type: http
    behavior: domain
    url: https://ru1.example:2097/rules/allow.mrs?config=42
    path: ./ruleset/889ba398fe6b7d4a32c59c9f58c3194c.mrs
    format: mrs
    interval: 86400
`,
		},
		{
			// inbound 10 present; not 20 or 30. Conn still keeps use: [group-Conn] so live
			// additions propagate without a profile reload; inbound-30 + inbound-20 rules
			// are dropped since the subscriber lacks them.
			name: "success.missing_one_inbound",
			sub: &entity.Subscriber{SubID: "x", Proxies: []entity.Proxy{
				{Name: "force-NL2", InboundID: 10, VLESS: &entity.VLESSProxy{Server: "nl2", Port: 1, UUID: uuidNL2force, Network: "tcp", Security: "tls"}},
			}},
			opts: partialOptions(),
			wantYAML: `
mode: rule
proxy-providers:
  group-Conn:
    type: http
    url: https://ru1.example:2097/sub/mihomo/tok123/proxies/groups/Conn
    path: ` + proxyProviderEntry("https://ru1.example:2097/sub/mihomo/tok123/proxies/groups/Conn", 1800, nil)["path"].(string) + `
    interval: 1800
proxy-groups:
  - name: smart
    type: select
    proxies:
      - DIRECT
  - name: Conn
    type: select
    proxies:
      - smart
    use:
      - group-Conn
    exclude-filter: ^__subgen_empty__$
rules:
  - MATCH,Conn
`,
		},
		{
			// no proxies at all: Conn still references group-Conn (which serves a sentinel
			// fallback filtered out by exclude-filter), inbound rules dropped.
			name: "empty_subscriber",
			sub:  &entity.Subscriber{SubID: "x"},
			opts: partialOptions(),
			wantYAML: `
mode: rule
proxy-providers:
  group-Conn:
    type: http
    url: https://ru1.example:2097/sub/mihomo/tok123/proxies/groups/Conn
    path: ` + proxyProviderEntry("https://ru1.example:2097/sub/mihomo/tok123/proxies/groups/Conn", 1800, nil)["path"].(string) + `
    interval: 1800
proxy-groups:
  - name: smart
    type: select
    proxies:
      - DIRECT
  - name: Conn
    type: select
    proxies:
      - smart
    use:
      - group-Conn
    exclude-filter: ^__subgen_empty__$
rules:
  - MATCH,Conn
`,
		},
		{
			// Health-check groups propagate health-check settings to their proxy-provider.
			// Pure-inbound groups omit proxies: and exclude-filter so empty state falls back
			// cleanly to the provider's direct entry.
			name: "success.url_test_health_check",
			sub:  fullSub(),
			opts: Options{
				BaseYAML:        "mode: rule",
				PublicBase:      "https://ru1.example:2097",
				Token:           "tok123",
				ProxiesInterval: 900,
				Groups: []mihomo.ProxyGroup{
					{
						ID:        1,
						Name:      "Auto",
						Type:      mihomo.GroupURLTest,
						URL:       "https://cp.cloudflare.com/generate_204",
						Interval:  utils.Ptr(120),
						Tolerance: utils.Ptr(50),
						Lazy:      utils.Ptr(false),
						Members: []mihomo.PolicyRef{
							{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr[int64](10)},
							{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr[int64](20)},
						},
					},
				},
				Rules: []mihomo.RoutingRule{
					{Type: mihomo.RuleMatch, Target: &mihomo.PolicyRef{Kind: mihomo.PolicyGroup, GroupID: utils.Ptr[int64](1)}},
				},
			},
			wantYAML: `
mode: rule
proxy-providers:
  group-Auto:
    type: http
    url: https://ru1.example:2097/sub/mihomo/tok123/proxies/groups/Auto
    path: ` + proxyProviderEntry("https://ru1.example:2097/sub/mihomo/tok123/proxies/groups/Auto", 900, nil)["path"].(string) + `
    interval: 900
    health-check:
      enable: true
      url: https://cp.cloudflare.com/generate_204
      interval: 120
      lazy: false
proxy-groups:
  - name: Auto
    type: url-test
    use:
      - group-Auto
    url: https://cp.cloudflare.com/generate_204
    interval: 120
    tolerance: 50
    lazy: false
rules:
  - MATCH,Auto
`,
		},
		{
			// A RULE-SET whose provider id has no match is dropped; with no groups or
			// inbound rules, the general proxies provider is emitted.
			name: "ruleset_unknown_provider_dropped",
			sub:  &entity.Subscriber{SubID: "x"},
			opts: Options{
				BaseYAML:   "mode: rule",
				PublicBase: "https://ru1.example:2097",
				Token:      "tok123",
				Rules: []mihomo.RoutingRule{
					{Type: mihomo.RuleRuleSet, ProviderID: utils.Ptr[int64](99), Target: &mihomo.PolicyRef{Kind: mihomo.PolicyDirect}},
					{Type: mihomo.RuleMatch, Target: &mihomo.PolicyRef{Kind: mihomo.PolicyDirect}},
				},
			},
			wantYAML: `
mode: rule
proxy-providers:
  proxies:
    type: http
    url: https://ru1.example:2097/sub/mihomo/tok123/proxies
    path: ` + proxyProviderEntry("https://ru1.example:2097/sub/mihomo/tok123/proxies", 0, nil)["path"].(string) + `
proxy-groups:
  - name: GLOBAL
    type: select
    proxies:
      - DIRECT
      - REJECT
    use:
      - proxies
    exclude-filter: ^__subgen_empty__$
rules:
  - MATCH,DIRECT
`,
		},
		{
			// Logical rules (AND/OR/NOT) render the nested-condition syntax verbatim.
			name: "logical_rules",
			sub:  &entity.Subscriber{SubID: "x"},
			opts: Options{
				BaseYAML:   "mode: rule",
				PublicBase: "https://ru1.example:2097",
				Token:      "tok123",
				Providers: []mihomo.RuleProvider{
					{ID: 5, Name: "ads", Behavior: "ipcidr", Format: "mrs", URL: "https://up/ads.mrs", Interval: 3600},
				},
				Rules: []mihomo.RoutingRule{
					{Type: mihomo.RuleAnd, Target: &mihomo.PolicyRef{Kind: mihomo.PolicyRejectDrop}, Children: []mihomo.RoutingRule{
						{Type: mihomo.RuleNetwork, Value: utils.Ptr("UDP")},
						{Type: mihomo.RuleDstPort, Value: utils.Ptr("443")},
					}},
					{Type: mihomo.RuleOr, Target: &mihomo.PolicyRef{Kind: mihomo.PolicyDirect}, Children: []mihomo.RoutingRule{
						{Type: mihomo.RuleAnd, Children: []mihomo.RoutingRule{
							{Type: mihomo.RuleDomainKeyword, Value: utils.Ptr("ad")},
							{Type: mihomo.RuleNetwork, Value: utils.Ptr("tcp")},
						}},
						{Type: mihomo.RuleRuleSet, ProviderID: utils.Ptr[int64](5), NoResolve: utils.Ptr(true)},
					}},
					{Type: mihomo.RuleNot, Target: &mihomo.PolicyRef{Kind: mihomo.PolicyReject}, Children: []mihomo.RoutingRule{
						{Type: mihomo.RuleProcessPathRegex, Value: utils.Ptr(`^/Applications/.*\.app/`)},
					}},
					{Type: mihomo.RuleMatch, Target: &mihomo.PolicyRef{Kind: mihomo.PolicyDirect}},
				},
			},
			wantYAML: `
mode: rule
proxy-providers:
  proxies:
    type: http
    url: https://ru1.example:2097/sub/mihomo/tok123/proxies
    path: ` + proxyProviderEntry("https://ru1.example:2097/sub/mihomo/tok123/proxies", 0, nil)["path"].(string) + `
proxy-groups:
  - name: GLOBAL
    type: select
    proxies:
      - DIRECT
      - REJECT
    use:
      - proxies
    exclude-filter: ^__subgen_empty__$
rules:
  - AND,((NETWORK,UDP),(DST-PORT,443)),REJECT-DROP
  - OR,((AND,((DOMAIN-KEYWORD,ad),(NETWORK,tcp))),(RULE-SET,ads,no-resolve)),DIRECT
  - NOT,((PROCESS-PATH-REGEX,^/Applications/.*\.app/)),REJECT
  - MATCH,DIRECT
rule-providers:
  ads:
    type: http
    behavior: ipcidr
    url: https://up/ads.mrs
    path: ./ruleset/df3e345c30010f5676f5495109239f58.mrs
    format: mrs
    interval: 3600
`,
		},
		{
			name: "success.hidden_global",
			sub:  &entity.Subscriber{Proxies: []entity.Proxy{{Name: "node", InboundID: 1, VLESS: &entity.VLESSProxy{}}}},
			opts: Options{
				HideGlobal:      true,
				PublicBase:      "https://ru1.example:2097",
				Token:           "tok123",
				ProxiesInterval: 3600,
				Groups: []mihomo.ProxyGroup{
					{Name: "Pick", Type: mihomo.GroupSelect, Members: []mihomo.PolicyRef{
						{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr[int64](1), Alias: "Via home"},
						{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr[int64](2), Alias: "Unavailable"},
					}},
				},
			},
			wantYAML: `
proxy-providers:
  group-Pick:
    type: http
    url: https://ru1.example:2097/sub/mihomo/tok123/proxies/groups/Pick
    path: ` + proxyProviderEntry("https://ru1.example:2097/sub/mihomo/tok123/proxies/groups/Pick", 3600, nil)["path"].(string) + `
    interval: 3600
proxy-groups:
  - {name: Pick, type: select, use: [group-Pick]}
  - {name: GLOBAL, type: select, proxies: [DIRECT, REJECT, Pick], hidden: true}
rules: []
`,
		},
		{
			name: "success.hide_existing_global",
			sub:  &entity.Subscriber{},
			opts: Options{HideGlobal: true, Groups: []mihomo.ProxyGroup{
				{Name: "GLOBAL", Type: mihomo.GroupSelect, Members: []mihomo.PolicyRef{{Kind: mihomo.PolicyReject}}},
			}},
			wantYAML: `
proxy-groups:
  - {name: GLOBAL, type: select, proxies: [REJECT], hidden: true}
rules: []
`,
		},
		{
			name: "success.authored_provider",
			sub:  &entity.Subscriber{SubID: "x"},
			opts: Options{
				BaseYAML:        "mode: rule",
				PublicBase:      "https://ru1.example:2097",
				Token:           "tok123",
				ProxiesInterval: 3600,
				Providers: []mihomo.RuleProvider{
					{ID: 3, Name: "my-own", Source: mihomo.RuleProviderAuthored, Behavior: "classical", Format: "text", Interval: 1800},
				},
				Rules: []mihomo.RoutingRule{
					{Type: mihomo.RuleRuleSet, ProviderID: utils.Ptr[int64](3), Target: &mihomo.PolicyRef{Kind: mihomo.PolicyReject}},
					{Type: mihomo.RuleMatch, Target: &mihomo.PolicyRef{Kind: mihomo.PolicyDirect}},
				},
			},
			wantYAML: `
mode: rule
proxy-providers:
  proxies:
    type: http
    url: https://ru1.example:2097/sub/mihomo/tok123/proxies
    path: ` + proxyProviderEntry("https://ru1.example:2097/sub/mihomo/tok123/proxies", 3600, nil)["path"].(string) + `
    interval: 3600
proxy-groups:
  - name: GLOBAL
    type: select
    proxies:
      - DIRECT
      - REJECT
    use:
      - proxies
    exclude-filter: ^__subgen_empty__$
rules:
  - RULE-SET,my-own,REJECT
  - MATCH,DIRECT
rule-providers:
  my-own:
    type: http
    behavior: classical
    format: text
    url: https://ru1.example:2097/sub/mihomo/tok123/rules/my-own
    path: ./ruleset/cd505e2c9967f2effd971f71ed2790a3.txt
    interval: 1800
`,
		},
		{
			// Direct inbound rule targets receive a hidden select wrapper group; UDP guards
			// continue to be emitted immediately after each guarded rule.
			name: "success.guard_unsupported_udp",
			sub:  &entity.Subscriber{Proxies: []entity.Proxy{{Name: "node", InboundID: 1, UDPDisabled: true, VLESS: &entity.VLESSProxy{}}}},
			opts: Options{
				BlockUnsupportedUDP: true,
				PublicBase:          "https://ru1.example:2097",
				Token:               "tok123",
				ProxiesInterval:     3600,
				Rules: []mihomo.RoutingRule{
					{Type: mihomo.RuleIPCIDR, Value: utils.Ptr("10.0.0.0/8"), NoResolve: utils.Ptr(true), Target: &mihomo.PolicyRef{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr[int64](1)}},
					{Type: mihomo.RuleDomain, Value: utils.Ptr("example.org"), Target: &mihomo.PolicyRef{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr[int64](1)}},
					{Type: mihomo.RuleMatch, Target: &mihomo.PolicyRef{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr[int64](1)}},
				},
			},
			wantYAML: `
proxy-providers:
  inbound-1:
    type: http
    url: https://ru1.example:2097/sub/mihomo/tok123/proxies/inbounds/1
    path: ` + proxyProviderEntry("https://ru1.example:2097/sub/mihomo/tok123/proxies/inbounds/1", 3600, nil)["path"].(string) + `
    interval: 3600
  proxies:
    type: http
    url: https://ru1.example:2097/sub/mihomo/tok123/proxies
    path: ` + proxyProviderEntry("https://ru1.example:2097/sub/mihomo/tok123/proxies", 3600, nil)["path"].(string) + `
    interval: 3600
proxy-groups:
  - name: _inbound_1
    type: select
    hidden: true
    use:
      - inbound-1
    exclude-filter: ^__subgen_empty__$
    empty-fallback: REJECT
  - name: GLOBAL
    type: select
    proxies:
      - DIRECT
      - REJECT
      - _inbound_1
    use:
      - proxies
    exclude-filter: ^__subgen_empty__$
rules:
  - IP-CIDR,10.0.0.0/8,_inbound_1,no-resolve
  - SUB-RULE,(NETWORK,UDP),udp-guard-1
  - DOMAIN,example.org,_inbound_1
  - AND,((NETWORK,UDP),(DOMAIN,example.org)),REJECT
  - MATCH,_inbound_1
  - NETWORK,UDP,REJECT
sub-rules:
  udp-guard-1:
    - IP-CIDR,10.0.0.0/8,REJECT,no-resolve
`,
		},
		{
			// When an operator already named a group _inbound_1, the synthetic wrapper
			// picks a non-colliding name (__inbound_1).
			name: "success.wrapper_name_collision_avoided",
			sub:  &entity.Subscriber{Proxies: []entity.Proxy{{Name: "node", InboundID: 1, VLESS: &entity.VLESSProxy{}}}},
			opts: Options{
				PublicBase: "https://ru1.example:2097",
				Token:      "tok123",
				Groups: []mihomo.ProxyGroup{
					{ID: 1, Name: "_inbound_1", Type: mihomo.GroupSelect, Members: []mihomo.PolicyRef{{Kind: mihomo.PolicyDirect}}},
				},
				Rules: []mihomo.RoutingRule{
					{Type: mihomo.RuleMatch, Target: &mihomo.PolicyRef{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr[int64](1)}},
				},
			},
			wantYAML: `
proxy-providers:
  inbound-1:
    type: http
    url: https://ru1.example:2097/sub/mihomo/tok123/proxies/inbounds/1
    path: ` + proxyProviderEntry("https://ru1.example:2097/sub/mihomo/tok123/proxies/inbounds/1", 0, nil)["path"].(string) + `
proxy-groups:
  - name: _inbound_1
    type: select
    proxies:
      - DIRECT
  - name: __inbound_1
    type: select
    hidden: true
    use:
      - inbound-1
    exclude-filter: ^__subgen_empty__$
    empty-fallback: REJECT
rules:
  - MATCH,__inbound_1
`,
		},
		{
			// Provider keys never collide with group names, static alias selectors, or
			// "default", and synthetic inbound wrappers never collide with static aliases.
			name: "success.provider_and_alias_collisions_avoided",
			sub:  &entity.Subscriber{Proxies: []entity.Proxy{{Name: "node", InboundID: 1, VLESS: &entity.VLESSProxy{}}}},
			opts: Options{
				PublicBase: "https://ru1.example:2097",
				Token:      "tok123",
				Groups: []mihomo.ProxyGroup{
					{ID: 1, Name: "Foo", Type: mihomo.GroupSelect, Members: []mihomo.PolicyRef{
						{Kind: mihomo.PolicyDirect, Alias: "_inbound_1"},
						{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr[int64](1)},
					}},
					{ID: 2, Name: "group-Foo", Type: mihomo.GroupSelect, Members: []mihomo.PolicyRef{{Kind: mihomo.PolicyDirect}}},
					{ID: 3, Name: "inbound-1", Type: mihomo.GroupSelect, Members: []mihomo.PolicyRef{{Kind: mihomo.PolicyDirect}}},
				},
				Rules: []mihomo.RoutingRule{
					{Type: mihomo.RuleMatch, Target: &mihomo.PolicyRef{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr[int64](1)}},
				},
			},
			wantYAML: `
proxy-providers:
  group-Foo_2:
    type: http
    url: https://ru1.example:2097/sub/mihomo/tok123/proxies/groups/Foo
    path: ` + proxyProviderEntry("https://ru1.example:2097/sub/mihomo/tok123/proxies/groups/Foo", 0, nil)["path"].(string) + `
  inbound-1_2:
    type: http
    url: https://ru1.example:2097/sub/mihomo/tok123/proxies/inbounds/1
    path: ` + proxyProviderEntry("https://ru1.example:2097/sub/mihomo/tok123/proxies/inbounds/1", 0, nil)["path"].(string) + `
proxy-groups:
  - name: Foo
    type: select
    proxies:
      - _inbound_1
    use:
      - group-Foo_2
    exclude-filter: ^__subgen_empty__$
  - name: group-Foo
    type: select
    proxies:
      - DIRECT
  - name: inbound-1
    type: select
    proxies:
      - DIRECT
  - name: _inbound_1
    type: select
    hidden: true
    proxies:
      - DIRECT
  - name: __inbound_1
    type: select
    hidden: true
    use:
      - inbound-1_2
    exclude-filter: ^__subgen_empty__$
    empty-fallback: REJECT
rules:
  - MATCH,__inbound_1
`,
		},
		{
			name:    "error.invalid_base_yaml",
			sub:     &entity.Subscriber{SubID: "x"},
			opts:    Options{BaseYAML: "mode: rule\n\tbad: : indent"},
			wantErr: true,
		},
	}

	t.Parallel()

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			out, err := Render(tc.sub, tc.opts)

			if tc.wantErr {
				require.Error(t, err)
				return
			}

			require.NoError(t, err)

			var got, want map[string]any
			require.NoError(t, yaml.Unmarshal(out, &got))
			require.NoError(t, yaml.Unmarshal([]byte(tc.wantYAML), &want))

			assert.Equal(t, want, got)
		})
	}
}

func TestRender_SelectDefaultSelected(t *testing.T) {
	t.Parallel()

	sub := &entity.Subscriber{
		SubID: "sub-1",
		Proxies: []entity.Proxy{
			{InboundID: 10, Name: "RU1-hy2", Hysteria2: &entity.Hysteria2Proxy{Server: "1.1.1.1", Port: 443, Password: "pw"}},
			{InboundID: 11, Name: "RU1-vless", VLESS: &entity.VLESSProxy{Server: "1.1.1.1", Port: 443, Network: "tcp", Security: "none"}},
		},
	}

	tt := []struct {
		name        string
		sub         *entity.Subscriber
		aliases     map[int64]string
		group       mihomo.ProxyGroup
		wantDefault string
		wantProxies []any
	}{
		{
			name: "mixed_select_inbound_first_uses_ordered_proxies_without_default_selected",
			sub:  sub,
			group: mihomo.ProxyGroup{
				ID: 1, Name: "Work", Type: mihomo.GroupSelect,
				Members: []mihomo.PolicyRef{
					{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr(int64(10))},
					{Kind: mihomo.PolicyDirect, Alias: "No VPN"},
				},
			},
			wantDefault: "",
			wantProxies: []any{"RU1-hy2", "No VPN"},
		},
		{
			name:    "mixed_select_uses_inbound_alias_in_ordered_proxies",
			sub:     sub,
			aliases: map[int64]string{10: "Work Hy2"},
			group: mihomo.ProxyGroup{
				ID: 1, Name: "Work", Type: mihomo.GroupSelect,
				Members: []mihomo.PolicyRef{
					{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr(int64(10))},
					{Kind: mihomo.PolicyDirect},
				},
			},
			wantDefault: "",
			wantProxies: []any{"Work Hy2", "DIRECT"},
		},
		{
			name:    "mixed_select_member_alias_overrides_inbound_alias_in_ordered_proxies",
			sub:     sub,
			aliases: map[int64]string{10: "Work Hy2"},
			group: mihomo.ProxyGroup{
				ID: 1, Name: "Work", Type: mihomo.GroupSelect,
				Members: []mihomo.PolicyRef{
					{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr(int64(10)), Alias: "Primary Work"},
					{Kind: mihomo.PolicyDirect},
				},
			},
			wantDefault: "",
			wantProxies: []any{"Primary Work", "DIRECT"},
		},
		{
			name: "mixed_select_falls_through_missing_first_inbound_in_ordered_proxies",
			sub:  sub,
			group: mihomo.ProxyGroup{
				ID: 1, Name: "Work", Type: mihomo.GroupSelect,
				Members: []mihomo.PolicyRef{
					{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr(int64(99))},
					{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr(int64(11))},
					{Kind: mihomo.PolicyDirect},
				},
			},
			wantDefault: "",
			wantProxies: []any{"RU1-vless", "DIRECT"},
		},
		{
			name: "mixed_select_no_available_inbound_before_static",
			sub:  sub,
			group: mihomo.ProxyGroup{
				ID: 1, Name: "Work", Type: mihomo.GroupSelect,
				Members: []mihomo.PolicyRef{
					{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr(int64(99))},
					{Kind: mihomo.PolicyDirect},
					{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr(int64(10))},
				},
			},
			wantDefault: "",
			wantProxies: []any{"DIRECT", "RU1-hy2"},
		},
		{
			name: "mixed_select_static_first_omits_default_selected",
			sub:  sub,
			group: mihomo.ProxyGroup{
				ID: 1, Name: "Main", Type: mihomo.GroupSelect,
				Members: []mihomo.PolicyRef{
					{Kind: mihomo.PolicyDirect},
					{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr(int64(10))},
				},
			},
			wantDefault: "",
		},
		{
			name: "pure_use_select_omits_default_selected",
			sub:  sub,
			group: mihomo.ProxyGroup{
				ID: 1, Name: "VPN", Type: mihomo.GroupSelect,
				Members: []mihomo.PolicyRef{
					{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr(int64(10))},
					{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr(int64(11))},
				},
			},
			wantDefault: "",
		},
		{
			name: "mixed_fallback_omits_default_selected",
			sub:  sub,
			group: mihomo.ProxyGroup{
				ID: 1, Name: "FB", Type: mihomo.GroupFallback,
				Members: []mihomo.PolicyRef{
					{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr(int64(10))},
					{Kind: mihomo.PolicyDirect},
				},
			},
			wantDefault: "",
		},
		{
			name: "explicit_default_second_inbound_in_pure_use",
			sub:  sub,
			group: mihomo.ProxyGroup{
				ID: 1, Name: "VPN", Type: mihomo.GroupSelect,
				Members: []mihomo.PolicyRef{
					{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr(int64(10))},
					{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr(int64(11)), Default: true},
				},
			},
			wantDefault: "RU1-vless",
		},
		{
			name: "explicit_default_second_inbound_in_mixed_ordered",
			sub:  sub,
			group: mihomo.ProxyGroup{
				ID: 1, Name: "Work", Type: mihomo.GroupSelect,
				Members: []mihomo.PolicyRef{
					{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr(int64(10))},
					{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr(int64(11)), Default: true},
					{Kind: mihomo.PolicyDirect},
				},
			},
			wantDefault: "RU1-vless",
			wantProxies: []any{"RU1-hy2", "RU1-vless", "DIRECT"},
		},
		{
			name: "explicit_default_second_static_in_pure_proxies",
			sub:  sub,
			group: mihomo.ProxyGroup{
				ID: 1, Name: "Mode", Type: mihomo.GroupSelect,
				Members: []mihomo.PolicyRef{
					{Kind: mihomo.PolicyDirect},
					{Kind: mihomo.PolicyReject, Default: true},
				},
			},
			wantDefault: "REJECT",
		},
		{
			name: "explicit_default_static_alias_in_mixed",
			sub:  sub,
			group: mihomo.ProxyGroup{
				ID: 1, Name: "Work", Type: mihomo.GroupSelect,
				Members: []mihomo.PolicyRef{
					{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr(int64(10))},
					{Kind: mihomo.PolicyDirect, Alias: "No VPN", Default: true},
				},
			},
			wantDefault: "No VPN",
			wantProxies: []any{"RU1-hy2", "No VPN"},
		},
		{
			name: "explicit_default_unavailable_inbound_falls_back_to_first_by_order",
			sub:  sub,
			group: mihomo.ProxyGroup{
				ID: 1, Name: "Work", Type: mihomo.GroupSelect,
				Members: []mihomo.PolicyRef{
					{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr(int64(10))},
					{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr(int64(99)), Default: true},
					{Kind: mihomo.PolicyDirect},
				},
			},
			wantDefault: "",
			wantProxies: []any{"RU1-hy2", "DIRECT"},
		},
	}

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			out, err := Render(tc.sub, Options{
				InboundAliases:  tc.aliases,
				Groups:          []mihomo.ProxyGroup{tc.group},
				PublicBase:      "https://sub.example:2097",
				Token:           "tok1",
				ProxiesInterval: 3600,
			})
			require.NoError(t, err)

			var doc struct {
				ProxyGroups []map[string]any `yaml:"proxy-groups"`
			}
			require.NoError(t, yaml.Unmarshal(out, &doc))
			require.NotEmpty(t, doc.ProxyGroups)

			got, exists := doc.ProxyGroups[0]["default-selected"]
			if tc.wantDefault == "" {
				assert.False(t, exists, "unexpected default-selected=%v", got)
			} else {
				assert.Equal(t, tc.wantDefault, got)
			}

			if tc.wantProxies != nil {
				assert.Equal(t, tc.wantProxies, doc.ProxyGroups[0]["proxies"])
			}
		})
	}
}

func TestRender_GroupHiddenFlag(t *testing.T) {
	t.Parallel()

	sub := &entity.Subscriber{
		Proxies: []entity.Proxy{
			{InboundID: 24, Name: "RU1-zapret-hy2", Hysteria2: &entity.Hysteria2Proxy{Server: "ru1.example", Port: 21443, Password: "pw"}},
		},
	}

	out, err := Render(sub, Options{
		Groups: []mihomo.ProxyGroup{
			{
				ID: 1, Name: "Visible", Type: mihomo.GroupSelect, Hidden: false,
				Members: []mihomo.PolicyRef{{Kind: mihomo.PolicyDirect}},
			},
			{
				ID: 2, Name: "AutoYT", Type: mihomo.GroupFallback, Hidden: true,
				URL: "https://www.youtube.com/generate_204", Interval: utils.Ptr(300), Lazy: utils.Ptr(true),
				Members: []mihomo.PolicyRef{
					{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr(int64(24))},
					{Kind: mihomo.PolicyGroup, GroupID: utils.Ptr(int64(1))},
				},
			},
		},
		PublicBase:      "https://sub.example:2097",
		Token:           "tok1",
		ProxiesInterval: 1800,
	})
	require.NoError(t, err)

	var doc struct {
		ProxyGroups []map[string]any `yaml:"proxy-groups"`
	}
	require.NoError(t, yaml.Unmarshal(out, &doc))

	byName := map[string]map[string]any{}
	for _, g := range doc.ProxyGroups {
		byName[g["name"].(string)] = g
	}

	_, visibleHasHidden := byName["Visible"]["hidden"]
	assert.False(t, visibleHasHidden, "group with Hidden=false must omit hidden key")
	assert.Equal(t, true, byName["AutoYT"]["hidden"], "group with Hidden=true must render hidden: true")
}

func TestRender_OrderedMixedGroups(t *testing.T) {
	t.Parallel()

	subFull := &entity.Subscriber{
		Proxies: []entity.Proxy{
			{InboundID: 10, Name: "RU1-smart", Hysteria2: &entity.Hysteria2Proxy{Server: "ru1.example", Port: 443, Password: "pw1"}},
			{InboundID: 24, Name: "RU1-zapret", Hysteria2: &entity.Hysteria2Proxy{Server: "ru1.example", Port: 21443, Password: "pw2"}},
		},
	}
	subNoZapret := &entity.Subscriber{
		Proxies: []entity.Proxy{
			{InboundID: 10, Name: "RU1-smart", Hysteria2: &entity.Hysteria2Proxy{Server: "ru1.example", Port: 443, Password: "pw1"}},
		},
	}

	t.Run("fallback_inbound_before_group_preserves_exact_order", func(t *testing.T) {
		t.Parallel()

		out, err := Render(subFull, Options{
			Groups: []mihomo.ProxyGroup{
				{
					ID: 1, Name: "Blocked", Type: mihomo.GroupSelect,
					Members: []mihomo.PolicyRef{{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr(int64(10))}},
				},
				{
					ID: 2, Name: "YouTubeAuto", Type: mihomo.GroupFallback, Hidden: true,
					URL: "https://www.youtube.com/generate_204", Interval: utils.Ptr(300), Lazy: utils.Ptr(true),
					Members: []mihomo.PolicyRef{
						{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr(int64(24))},
						{Kind: mihomo.PolicyGroup, GroupID: utils.Ptr(int64(1))},
					},
				},
			},
			Rules: []mihomo.RoutingRule{
				// Direct rule targeting the SAME inbound must reuse the existing _inbound_24 wrapper.
				{Type: mihomo.RuleDomainSuffix, Value: utils.Ptr("youtu.be"), Target: &mihomo.PolicyRef{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr(int64(24))}},
				{Type: mihomo.RuleMatch, Target: &mihomo.PolicyRef{Kind: mihomo.PolicyGroup, GroupID: utils.Ptr(int64(2))}},
			},
			PublicBase:      "https://sub.example:2097",
			Token:           "tok1",
			ProxiesInterval: 1800,
		})
		require.NoError(t, err)

		var doc struct {
			ProxyGroups    []map[string]any          `yaml:"proxy-groups"`
			ProxyProviders map[string]map[string]any `yaml:"proxy-providers"`
			Rules          []string                  `yaml:"rules"`
		}
		require.NoError(t, yaml.Unmarshal(out, &doc))

		byName := map[string]map[string]any{}
		for _, g := range doc.ProxyGroups {
			byName[g["name"].(string)] = g
		}

		yt := byName["YouTubeAuto"]
		require.NotNil(t, yt)
		assert.Equal(t, true, yt["hidden"])
		assert.Equal(t, []any{"_inbound_24", "Blocked"}, yt["proxies"])
		assert.Nil(t, yt["use"], "wrapped ordered fallback must not set use: directly")
		assert.Nil(t, yt["exclude-filter"])

		wrapper := byName["_inbound_24"]
		require.NotNil(t, wrapper)
		assert.Equal(t, "select", wrapper["type"])
		assert.Equal(t, true, wrapper["hidden"])
		assert.Equal(t, []any{"inbound-24"}, wrapper["use"])
		assert.Equal(t, emptyProxyExcludeFilter, wrapper["exclude-filter"])
		assert.Equal(t, "REJECT", wrapper["empty-fallback"])

		prov := doc.ProxyProviders["inbound-24"]
		require.NotNil(t, prov)
		assert.Equal(t, "https://sub.example:2097/sub/mihomo/tok1/proxies/inbounds/24", prov["url"])
		assert.Nil(t, prov["health-check"], "parent fallback probes _inbound_24 directly; provider health-check would duplicate probes")

		// Direct rule reused _inbound_24 without creating a second provider.
		assert.Contains(t, doc.Rules, "DOMAIN-SUFFIX,youtu.be,_inbound_24")
		assert.Len(t, doc.ProxyProviders, 2) // group-Blocked + inbound-24
	})

	t.Run("fallback_omits_unavailable_inbound_member", func(t *testing.T) {
		t.Parallel()

		out, err := Render(subNoZapret, Options{
			Groups: []mihomo.ProxyGroup{
				{
					ID: 1, Name: "Blocked", Type: mihomo.GroupSelect,
					Members: []mihomo.PolicyRef{{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr(int64(10))}},
				},
				{
					ID: 2, Name: "YouTubeAuto", Type: mihomo.GroupFallback,
					Members: []mihomo.PolicyRef{
						{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr(int64(24))},
						{Kind: mihomo.PolicyGroup, GroupID: utils.Ptr(int64(1))},
					},
				},
			},
			PublicBase:      "https://sub.example:2097",
			Token:           "tok1",
			ProxiesInterval: 1800,
		})
		require.NoError(t, err)

		var doc struct {
			ProxyGroups    []map[string]any          `yaml:"proxy-groups"`
			ProxyProviders map[string]map[string]any `yaml:"proxy-providers"`
		}
		require.NoError(t, yaml.Unmarshal(out, &doc))

		byName := map[string]map[string]any{}
		for _, g := range doc.ProxyGroups {
			byName[g["name"].(string)] = g
		}

		assert.Equal(t, []any{"Blocked"}, byName["YouTubeAuto"]["proxies"])
		assert.Nil(t, byName["_inbound_24"])
		assert.Nil(t, doc.ProxyProviders["inbound-24"])
	})

	t.Run("fallback_static_before_inbound_uses_native_use_without_wrappers", func(t *testing.T) {
		t.Parallel()

		out, err := Render(subFull, Options{
			Groups: []mihomo.ProxyGroup{
				{
					ID: 1, Name: "Blocked", Type: mihomo.GroupSelect,
					Members: []mihomo.PolicyRef{{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr(int64(10))}},
				},
				{
					ID: 2, Name: "StaticFirst", Type: mihomo.GroupFallback,
					Members: []mihomo.PolicyRef{
						{Kind: mihomo.PolicyGroup, GroupID: utils.Ptr(int64(1))},
						{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr(int64(24))},
					},
				},
			},
			PublicBase:      "https://sub.example:2097",
			Token:           "tok1",
			ProxiesInterval: 1800,
		})
		require.NoError(t, err)

		var doc struct {
			ProxyGroups []map[string]any `yaml:"proxy-groups"`
		}
		require.NoError(t, yaml.Unmarshal(out, &doc))

		byName := map[string]map[string]any{}
		for _, g := range doc.ProxyGroups {
			byName[g["name"].(string)] = g
		}

		sf := byName["StaticFirst"]
		assert.Equal(t, []any{"Blocked"}, sf["proxies"])
		assert.Equal(t, []any{"group-StaticFirst"}, sf["use"])
		assert.Nil(t, byName["_inbound_24"])
	})

	t.Run("relay_inbound_group_inbound_preserves_chain_order", func(t *testing.T) {
		t.Parallel()

		out, err := Render(subFull, Options{
			Groups: []mihomo.ProxyGroup{
				{
					ID: 1, Name: "Mid", Type: mihomo.GroupSelect,
					Members: []mihomo.PolicyRef{{Kind: mihomo.PolicyDirect}},
				},
				{
					ID: 2, Name: "Chain", Type: mihomo.GroupRelay, Hidden: true,
					Members: []mihomo.PolicyRef{
						{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr(int64(10))},
						{Kind: mihomo.PolicyGroup, GroupID: utils.Ptr(int64(1))},
						{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr(int64(24))},
					},
				},
			},
			PublicBase:      "https://sub.example:2097",
			Token:           "tok1",
			ProxiesInterval: 1800,
		})
		require.NoError(t, err)

		var doc struct {
			ProxyGroups    []map[string]any          `yaml:"proxy-groups"`
			ProxyProviders map[string]map[string]any `yaml:"proxy-providers"`
		}
		require.NoError(t, yaml.Unmarshal(out, &doc))

		byName := map[string]map[string]any{}
		for _, g := range doc.ProxyGroups {
			byName[g["name"].(string)] = g
		}

		assert.Equal(t, []any{"_inbound_10", "Mid", "_inbound_24"}, byName["Chain"]["proxies"])
		assert.Equal(t, true, byName["Chain"]["hidden"])
		assert.Nil(t, doc.ProxyProviders["inbound-10"]["health-check"], "relay does not use health-check")
	})

	t.Run("distinct_health_check_urls_share_single_wrapper", func(t *testing.T) {
		t.Parallel()

		out, err := Render(subFull, Options{
			Groups: []mihomo.ProxyGroup{
				{
					ID: 1, Name: "FB1", Type: mihomo.GroupFallback, URL: "https://www.youtube.com/generate_204",
					Members: []mihomo.PolicyRef{
						{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr(int64(24))},
						{Kind: mihomo.PolicyDirect},
					},
				},
				{
					ID: 2, Name: "FB2", Type: mihomo.GroupFallback, URL: "https://cp.cloudflare.com/generate_204",
					Members: []mihomo.PolicyRef{
						{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr(int64(24))},
						{Kind: mihomo.PolicyDirect},
					},
				},
			},
			PublicBase:      "https://sub.example:2097",
			Token:           "tok1",
			ProxiesInterval: 1800,
		})
		require.NoError(t, err)

		var doc struct {
			ProxyGroups    []map[string]any          `yaml:"proxy-groups"`
			ProxyProviders map[string]map[string]any `yaml:"proxy-providers"`
		}
		require.NoError(t, yaml.Unmarshal(out, &doc))

		byName := map[string]map[string]any{}
		for _, g := range doc.ProxyGroups {
			byName[g["name"].(string)] = g
		}

		// Both fallback groups track per-testUrl health state on _inbound_24 inside Mihomo,
		// so they reuse one wrapper and one HTTP provider without duplicate health-checks.
		assert.Equal(t, []any{"_inbound_24", "DIRECT"}, byName["FB1"]["proxies"])
		assert.Equal(t, []any{"_inbound_24", "DIRECT"}, byName["FB2"]["proxies"])
		assert.Nil(t, byName["__inbound_24"])
		assert.Len(t, doc.ProxyProviders, 1)
		assert.Nil(t, doc.ProxyProviders["inbound-24"]["health-check"])
		assert.Equal(t, emptyProxyExcludeFilter, byName["_inbound_24"]["exclude-filter"])
		assert.Equal(t, "REJECT", byName["_inbound_24"]["empty-fallback"])
	})

	t.Run("select_inbound_before_static_preserves_exact_order_with_named_wrappers", func(t *testing.T) {
		t.Parallel()

		out, err := Render(subFull, Options{
			InboundAliases: map[int64]string{10: "Smart RU"},
			Groups: []mihomo.ProxyGroup{
				{
					ID: 1, Name: "WorkProto", Type: mihomo.GroupSelect,
					Members: []mihomo.PolicyRef{
						{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr(int64(24)), Alias: "Zapret Work"},
						{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr(int64(10))},
						{Kind: mihomo.PolicyDirect, Alias: "No VPN"},
					},
				},
			},
			PublicBase:      "https://sub.example:2097",
			Token:           "tok1",
			ProxiesInterval: 1800,
		})
		require.NoError(t, err)

		var doc struct {
			ProxyGroups    []map[string]any          `yaml:"proxy-groups"`
			ProxyProviders map[string]map[string]any `yaml:"proxy-providers"`
		}
		require.NoError(t, yaml.Unmarshal(out, &doc))

		byName := map[string]map[string]any{}
		for _, g := range doc.ProxyGroups {
			byName[g["name"].(string)] = g
		}

		wp := byName["WorkProto"]
		require.NotNil(t, wp)
		assert.Equal(t, []any{"Zapret Work", "Smart RU", "No VPN"}, wp["proxies"])
		assert.Nil(t, wp["use"], "wrapped ordered select must not set use: directly")
		assert.Nil(t, wp["default-selected"], "first member is already at index 0")

		zw := byName["Zapret Work"]
		require.NotNil(t, zw)
		assert.Equal(t, "select", zw["type"])
		assert.Equal(t, true, zw["hidden"])
		assert.Equal(t, []any{"inbound-24"}, zw["use"])
		assert.Equal(t, emptyProxyExcludeFilter, zw["exclude-filter"])
		assert.Equal(t, "REJECT", zw["empty-fallback"])

		sr := byName["Smart RU"]
		require.NotNil(t, sr)
		assert.Equal(t, "select", sr["type"])
		assert.Equal(t, true, sr["hidden"])
		assert.Equal(t, []any{"inbound-10"}, sr["use"])
		assert.Equal(t, emptyProxyExcludeFilter, sr["exclude-filter"])
		assert.Equal(t, "REJECT", sr["empty-fallback"])

		nv := byName["No VPN"]
		require.NotNil(t, nv)
		assert.Equal(t, true, nv["hidden"])
		assert.Equal(t, []any{"DIRECT"}, nv["proxies"])

		assert.Equal(t, "https://sub.example:2097/sub/mihomo/tok1/proxies/inbounds/24", doc.ProxyProviders["inbound-24"]["url"])
		assert.Equal(t, "https://sub.example:2097/sub/mihomo/tok1/proxies/inbounds/10", doc.ProxyProviders["inbound-10"]["url"])
	})

	t.Run("select_static_before_inbound_uses_native_use_without_wrappers", func(t *testing.T) {
		t.Parallel()

		out, err := Render(subFull, Options{
			Groups: []mihomo.ProxyGroup{
				{
					ID: 1, Name: "DirectFirst", Type: mihomo.GroupSelect,
					Members: []mihomo.PolicyRef{
						{Kind: mihomo.PolicyDirect, Alias: "No VPN"},
						{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr(int64(24))},
					},
				},
			},
			PublicBase:      "https://sub.example:2097",
			Token:           "tok1",
			ProxiesInterval: 1800,
		})
		require.NoError(t, err)

		var doc struct {
			ProxyGroups    []map[string]any          `yaml:"proxy-groups"`
			ProxyProviders map[string]map[string]any `yaml:"proxy-providers"`
		}
		require.NoError(t, yaml.Unmarshal(out, &doc))

		byName := map[string]map[string]any{}
		for _, g := range doc.ProxyGroups {
			byName[g["name"].(string)] = g
		}

		df := byName["DirectFirst"]
		require.NotNil(t, df)
		assert.Equal(t, []any{"No VPN"}, df["proxies"])
		assert.Equal(t, []any{"group-DirectFirst"}, df["use"])
		assert.Nil(t, doc.ProxyProviders["inbound-24"])
		assert.Nil(t, byName["RU1-zapret"])
	})

	t.Run("select_and_fallback_share_inbound_provider_and_dedup_select_wrappers", func(t *testing.T) {
		t.Parallel()

		out, err := Render(subFull, Options{
			Groups: []mihomo.ProxyGroup{
				{
					ID: 1, Name: "SelA", Type: mihomo.GroupSelect,
					Members: []mihomo.PolicyRef{
						{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr(int64(24))},
						{Kind: mihomo.PolicyDirect},
					},
				},
				{
					ID: 2, Name: "SelB", Type: mihomo.GroupSelect,
					Members: []mihomo.PolicyRef{
						{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr(int64(24))},
						{Kind: mihomo.PolicyReject},
					},
				},
				{
					ID: 3, Name: "FB", Type: mihomo.GroupFallback,
					Members: []mihomo.PolicyRef{
						{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr(int64(24))},
						{Kind: mihomo.PolicyDirect},
					},
				},
			},
			PublicBase:      "https://sub.example:2097",
			Token:           "tok1",
			ProxiesInterval: 1800,
		})
		require.NoError(t, err)

		var doc struct {
			ProxyGroups    []map[string]any          `yaml:"proxy-groups"`
			ProxyProviders map[string]map[string]any `yaml:"proxy-providers"`
		}
		require.NoError(t, yaml.Unmarshal(out, &doc))

		seenNames := map[string]int{}
		byName := map[string]map[string]any{}

		for _, g := range doc.ProxyGroups {
			name := g["name"].(string)
			seenNames[name]++
			byName[name] = g
		}

		assert.Equal(t, []any{"RU1-zapret", "DIRECT"}, byName["SelA"]["proxies"])
		assert.Equal(t, []any{"RU1-zapret", "REJECT"}, byName["SelB"]["proxies"])
		assert.Equal(t, []any{"_inbound_24", "DIRECT"}, byName["FB"]["proxies"])
		assert.Equal(t, 1, seenNames["RU1-zapret"], "named select wrapper must be emitted once")
		assert.Equal(t, 1, seenNames["_inbound_24"], "anonymous fallback wrapper must be emitted once")
		assert.Len(t, doc.ProxyProviders, 1, "select and fallback wrappers must share one inbound-24 provider")
		assert.NotNil(t, doc.ProxyProviders["inbound-24"])
	})
}

func TestRender_MultipleMatchAndPassUDPGuard(t *testing.T) {
	t.Parallel()

	sub := &entity.Subscriber{
		Proxies: []entity.Proxy{
			{InboundID: 10, Name: "WorkVLESS", UDPDisabled: true, VLESS: &entity.VLESSProxy{Server: "ru1.example", Port: 10583, UUID: uuidRU1force}},
			{InboundID: 20, Name: "NL2", Hysteria2: &entity.Hysteria2Proxy{Server: "nl2.example", Port: 443, Password: "pw"}},
		},
	}

	out, err := Render(sub, Options{
		BlockUnsupportedUDP: true,
		Groups: []mihomo.ProxyGroup{
			{
				ID: 1, Name: "WorkVPN", Type: mihomo.GroupSelect,
				Members: []mihomo.PolicyRef{{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr(int64(10))}},
			},
			{
				// Direct PASS member -> upper MATCH must NOT emit NETWORK,UDP,REJECT.
				ID: 2, Name: "AllThroughWork", Type: mihomo.GroupSelect,
				Members: []mihomo.PolicyRef{
					{Kind: mihomo.PolicyPass, Alias: "No"},
					{Kind: mihomo.PolicyGroup, GroupID: utils.Ptr(int64(1)), Alias: "Yes"},
				},
			},
			{
				// Transitive PASS via group 2 -> DOMAIN-SUFFIX must NOT emit UDP guard.
				ID: 3, Name: "NestedPass", Type: mihomo.GroupSelect,
				Members: []mihomo.PolicyRef{
					{Kind: mihomo.PolicyGroup, GroupID: utils.Ptr(int64(2))},
					{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr(int64(20))},
				},
			},
			{
				// Normal group without PASS -> keeps its UDP guard.
				ID: 4, Name: "Default", Type: mihomo.GroupSelect,
				Members: []mihomo.PolicyRef{
					{Kind: mihomo.PolicyDirect},
					{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr(int64(20))},
				},
			},
		},
		Rules: []mihomo.RoutingRule{
			{Type: mihomo.RuleMatch, Target: &mihomo.PolicyRef{Kind: mihomo.PolicyGroup, GroupID: utils.Ptr(int64(2))}},
			{Type: mihomo.RuleMatch, Target: &mihomo.PolicyRef{Kind: mihomo.PolicyPass}},
			// Non-last MATCH on an unavailable inbound (999) drops both the rule and its UDP guard.
			{Type: mihomo.RuleMatch, Target: &mihomo.PolicyRef{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr(int64(999))}},
			// Non-last MATCH on an available inbound (10) keeps its NETWORK,UDP,REJECT guard.
			{Type: mihomo.RuleMatch, Target: &mihomo.PolicyRef{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr(int64(10))}},
			// no-resolve rule targeting a transitive PASS group must NOT create a udp-guard sub-rule.
			{Type: mihomo.RuleIPCIDR, Value: utils.Ptr("198.51.100.0/24"), NoResolve: utils.Ptr(true), Target: &mihomo.PolicyRef{Kind: mihomo.PolicyGroup, GroupID: utils.Ptr(int64(3))}},
			// Logical rule targeting a transitive PASS group must NOT emit a UDP guard.
			{
				Type: mihomo.RuleOr,
				Children: []mihomo.RoutingRule{
					{Type: mihomo.RuleDomainSuffix, Value: utils.Ptr("google.com")},
					{Type: mihomo.RuleDomainSuffix, Value: utils.Ptr("gstatic.com")},
				},
				Target: &mihomo.PolicyRef{Kind: mihomo.PolicyGroup, GroupID: utils.Ptr(int64(3))},
			},
			// Non-PASS no-resolve rule still receives udp-guard-1.
			{Type: mihomo.RuleIPCIDR, Value: utils.Ptr("203.0.113.0/24"), NoResolve: utils.Ptr(true), Target: &mihomo.PolicyRef{Kind: mihomo.PolicyGroup, GroupID: utils.Ptr(int64(1))}},
			{Type: mihomo.RuleDomainSuffix, Value: utils.Ptr("shop.example.com"), Target: &mihomo.PolicyRef{Kind: mihomo.PolicyGroup, GroupID: utils.Ptr(int64(1))}},
			{Type: mihomo.RuleMatch, Target: &mihomo.PolicyRef{Kind: mihomo.PolicyGroup, GroupID: utils.Ptr(int64(4))}},
		},
		PublicBase:      "https://sub.example:2097",
		Token:           "tok1",
		ProxiesInterval: 1800,
	})
	require.NoError(t, err)

	var doc struct {
		Rules    []string            `yaml:"rules"`
		SubRules map[string][]string `yaml:"sub-rules"`
	}
	require.NoError(t, yaml.Unmarshal(out, &doc))

	assert.Equal(t, []string{
		"MATCH,AllThroughWork",
		"MATCH,PASS",
		"MATCH,_inbound_10",
		"NETWORK,UDP,REJECT",
		"IP-CIDR,198.51.100.0/24,NestedPass,no-resolve",
		"OR,((DOMAIN-SUFFIX,google.com),(DOMAIN-SUFFIX,gstatic.com)),NestedPass",
		"IP-CIDR,203.0.113.0/24,WorkVPN,no-resolve",
		"SUB-RULE,(NETWORK,UDP),udp-guard-1",
		"DOMAIN-SUFFIX,shop.example.com,WorkVPN",
		"AND,((NETWORK,UDP),(DOMAIN-SUFFIX,shop.example.com)),REJECT",
		"MATCH,Default",
		"NETWORK,UDP,REJECT",
	}, doc.Rules)
	assert.Equal(t, map[string][]string{
		"udp-guard-1": {"IP-CIDR,203.0.113.0/24,REJECT,no-resolve"},
	}, doc.SubRules)
}

func TestComputePassGroups_ExactOnCycles(t *testing.T) {
	t.Parallel()

	// Even on an unvalidated cyclic graph (A -> [B, PASS], B -> [A], C -> [DIRECT]),
	// reverse BFS accurately marks both A and B as PASS-reachable without recursing.
	got := computePassGroups([]mihomo.ProxyGroup{
		{ID: 1, Members: []mihomo.PolicyRef{{Kind: mihomo.PolicyGroup, GroupID: utils.Ptr(int64(2))}, {Kind: mihomo.PolicyPass}}},
		{ID: 2, Members: []mihomo.PolicyRef{{Kind: mihomo.PolicyGroup, GroupID: utils.Ptr(int64(1))}}},
		{ID: 3, Members: []mihomo.PolicyRef{{Kind: mihomo.PolicyDirect}}},
	})

	assert.True(t, got[1])
	assert.True(t, got[2])
	assert.False(t, got[3])
}
