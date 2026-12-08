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
		PublicBase: "https://ru1.example:2097",
		ConfigID:   42,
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

// fullWant is the whole expected rendered doc for fullSub()/fullOptions(): base knobs
// preserved, the three proxies mapped (reality with fingerprint, reality without, tls
// with alpn+flow), groups resolved (smart→DIRECT fallback; Connection→group+two
// inbound proxy names), rules retargeted to inbound proxy names with the missing-inbound
// rule dropped and MATCH last, and the mirrored rule-provider pointing at /rules/.
const fullWant = `
mode: rule
dns:
  enable: true
  enhanced-mode: fake-ip
proxies:
  - name: smart-NL2
    type: vless
    server: nl2.example
    port: 35740
    uuid: 11111111-1111-1111-1111-111111111111
    udp: true
    network: tcp
    tls: true
    servername: www.sony.com
    client-fingerprint: chrome
    reality-opts:
      public-key: PBK
      short-id: sid
      support-x25519mlkem768: true
  - name: force-NL2
    type: vless
    server: nl2.example
    port: 35741
    uuid: 22222222-2222-2222-2222-222222222222
    udp: true
    network: tcp
    tls: true
    servername: www.sony.com
    reality-opts:
      public-key: PBK
      short-id: sid
      support-x25519mlkem768: true
  - name: force-RU1
    type: vless
    server: ru1.example
    port: 8443
    uuid: 33333333-3333-3333-3333-333333333333
    udp: true
    network: tcp
    flow: xtls-rprx-vision
    tls: true
    servername: ru1.example
    alpn:
      - http/1.1
proxy-groups:
  - name: smart
    type: select
    proxies:
      - DIRECT
  - name: Connection
    type: select
    proxies:
      - smart
      - force-NL2
      - force-RU1
rules:
  - GEOIP,private,DIRECT,no-resolve
  - RULE-SET,allow,smart-NL2
  - MATCH,Connection
rule-providers:
  allow:
    type: http
    behavior: domain
    url: https://ru1.example:2097/rules/allow.mrs?config=42
    path: ./ruleset/889ba398fe6b7d4a32c59c9f58c3194c.mrs
    format: mrs
    interval: 86400
`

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
			name:     "success.groups_rules_proxies",
			sub:      fullSub(),
			opts:     fullOptions(),
			wantYAML: fullWant,
		},
		{
			// inbound 10 present; not 20 or 30. inbound-20 dropped from the selector,
			// inbound-30 + inbound-20 rules dropped, smart stays its DIRECT fallback.
			name: "success.missing_one_inbound",
			sub: &entity.Subscriber{SubID: "x", Proxies: []entity.Proxy{
				{Name: "force-NL2", InboundID: 10, VLESS: &entity.VLESSProxy{Server: "nl2", Port: 1, UUID: uuidNL2force, Network: "tcp", Security: "tls"}},
			}},
			opts: partialOptions(),
			wantYAML: `
mode: rule
proxies:
  - name: force-NL2
    type: vless
    server: nl2
    port: 1
    uuid: 22222222-2222-2222-2222-222222222222
    udp: true
    network: tcp
    tls: true
    servername: nl2
proxy-groups:
  - name: smart
    type: select
    proxies:
      - DIRECT
  - name: Conn
    type: select
    proxies:
      - smart
      - force-NL2
rules:
  - MATCH,Conn
`,
		},
		{
			// no proxies at all: both inbounds dropped (only the group ref remains in
			// Conn), every inbound rule dropped, smart falls back to DIRECT.
			name: "empty_subscriber",
			sub:  &entity.Subscriber{SubID: "x"},
			opts: partialOptions(),
			wantYAML: `
mode: rule
proxies: []
proxy-groups:
  - name: smart
    type: select
    proxies:
      - DIRECT
  - name: Conn
    type: select
    proxies:
      - smart
rules:
  - MATCH,Conn
`,
		},
		{
			// A RULE-SET whose provider id has no match (config-global providers make this
			// unreachable in practice) is dropped, like an unresolvable target.
			name: "ruleset_unknown_provider_dropped",
			sub:  &entity.Subscriber{SubID: "x"},
			opts: Options{
				BaseYAML: "mode: rule",
				Rules: []mihomo.RoutingRule{
					{Type: mihomo.RuleRuleSet, ProviderID: utils.Ptr[int64](99), Target: &mihomo.PolicyRef{Kind: mihomo.PolicyDirect}},
					{Type: mihomo.RuleMatch, Target: &mihomo.PolicyRef{Kind: mihomo.PolicyDirect}},
				},
			},
			wantYAML: `
mode: rule
proxies: []
proxy-groups: []
rules:
  - MATCH,DIRECT
`,
		},
		{
			// Logical rules (AND/OR/NOT) render the nested-condition syntax verbatim,
			// including a RULE-SET sub-condition (provider name from id) and a logical
			// condition nested inside another. This is the QUIC-block use case + nesting.
			name: "logical_rules",
			sub:  &entity.Subscriber{SubID: "x"},
			opts: Options{
				BaseYAML: "mode: rule",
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
proxies: []
proxy-groups: []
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
			// A plain hysteria2 node (China dual-stack, Design A) renders as type hysteria2 —
			// no UUID, no dialer-proxy.
			name: "success.hysteria2",
			sub: &entity.Subscriber{SubID: "x", Proxies: []entity.Proxy{
				{Name: "RU1-hy2", InboundID: 40, Hysteria2: &entity.Hysteria2Proxy{
					Server: "ru1.example", Port: 443,
					Password: "pw", Obfs: "salamander", ObfsPassword: "obfs",
					SNI: "ru1.example", Up: "50 Mbps", Down: "100 Mbps",
				}},
			}},
			opts: Options{BaseYAML: "mode: rule", Rules: []mihomo.RoutingRule{
				{Type: mihomo.RuleMatch, Target: &mihomo.PolicyRef{Kind: mihomo.PolicyDirect}},
			}},
			wantYAML: `
mode: rule
proxies:
  - name: RU1-hy2
    udp: true
    type: hysteria2
    server: ru1.example
    port: 443
    password: pw
    obfs: salamander
    obfs-password: obfs
    sni: ru1.example
    up: 50 Mbps
    down: 100 Mbps
proxy-groups: []
rules:
  - MATCH,DIRECT
`,
		},
		{
			name: "success.hidden_global",
			sub:  &entity.Subscriber{Proxies: []entity.Proxy{{Name: "node", InboundID: 1, VLESS: &entity.VLESSProxy{}}}},
			opts: Options{HideGlobal: true, InboundAliases: map[int64]string{1: "Home"}, Groups: []mihomo.ProxyGroup{
				{Name: "Pick", Type: mihomo.GroupSelect, Members: []mihomo.PolicyRef{
					{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr[int64](1), Alias: "Via home"},
					{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr[int64](2), Alias: "Unavailable"},
				}},
			}},
			wantYAML: `
proxies:
  - {name: Home, type: vless, udp: true, uuid: "00000000-0000-0000-0000-000000000000", server: "", port: 0, network: tcp}
proxy-groups:
  - {name: Pick, type: select, proxies: [Via home]}
  - {name: Via home, type: select, proxies: [Home], hidden: true}
  - {name: GLOBAL, type: select, proxies: [DIRECT, REJECT, Home, Pick, Via home], hidden: true}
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
proxies: []
proxy-groups:
  - {name: GLOBAL, type: select, proxies: [REJECT], hidden: true}
rules: []
`,
		},
		{
			name: "success.authored_provider",
			sub:  &entity.Subscriber{SubID: "x"},
			opts: Options{
				BaseYAML:   "mode: rule",
				PublicBase: "https://ru1.example:2097",
				Token:      "tok123",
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
proxies: []
proxy-groups: []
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
			name: "success.guard_unsupported_udp",
			sub:  &entity.Subscriber{Proxies: []entity.Proxy{{Name: "node", InboundID: 1, UDPDisabled: true, VLESS: &entity.VLESSProxy{}}}},
			opts: Options{BlockUnsupportedUDP: true, Rules: []mihomo.RoutingRule{
				{Type: mihomo.RuleIPCIDR, Value: utils.Ptr("10.0.0.0/8"), NoResolve: utils.Ptr(true), Target: &mihomo.PolicyRef{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr[int64](1)}},
				{Type: mihomo.RuleDomain, Value: utils.Ptr("example.org"), Target: &mihomo.PolicyRef{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr[int64](1)}},
				{Type: mihomo.RuleMatch, Target: &mihomo.PolicyRef{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr[int64](1)}},
			}},
			wantYAML: `
proxies:
  - {name: node, type: vless, udp: false, uuid: "00000000-0000-0000-0000-000000000000", server: "", port: 0, network: tcp}
proxy-groups: []
rules:
  - IP-CIDR,10.0.0.0/8,node,no-resolve
  - SUB-RULE,(NETWORK,UDP),udp-guard-1
  - DOMAIN,example.org,node
  - AND,((NETWORK,UDP),(DOMAIN,example.org)),REJECT
  - MATCH,node
  - NETWORK,UDP,REJECT
sub-rules:
  udp-guard-1:
    - IP-CIDR,10.0.0.0/8,REJECT,no-resolve
`,
		},
		{
			name: "success.tls_client_fingerprint",
			sub: &entity.Subscriber{Proxies: []entity.Proxy{{
				Name: "kz1-xhttp", InboundID: 1,
				VLESS: &entity.VLESSProxy{
					Server: "kz1.example", Port: 28443, UUID: uuidNL2smart,
					Network: entity.NetworkXHTTP, Security: "tls",
					SNI: "kz1.example", ALPN: []string{"h2"}, Fingerprint: "chrome",
					XHTTP: entity.XHTTPSettings{Path: "/xhttp", Mode: "stream-one"},
				},
			}}},
			opts: Options{},
			wantYAML: `
proxies:
  - name: kz1-xhttp
    type: vless
    server: kz1.example
    port: 28443
    uuid: 11111111-1111-1111-1111-111111111111
    udp: true
    network: xhttp
    tls: true
    servername: kz1.example
    client-fingerprint: chrome
    alpn:
      - h2
    xhttp-opts:
      mode: stream-one
      path: /xhttp
proxy-groups: []
rules: []
`,
		},
		{
			name: "success.xhttp_reality_padding_reuse_xudp",
			sub: &entity.Subscriber{Proxies: []entity.Proxy{{
				Name: "kz1-xhttp-reality", InboundID: 1,
				VLESS: &entity.VLESSProxy{
					Server: "kz1.example", Port: 443, UUID: uuidNL2smart,
					Network: entity.NetworkXHTTP, Security: "reality",
					PublicKey: "PBK", ShortID: "9f6abb", ServerName: "yandex.ru", Fingerprint: "firefox",
					XHTTP: entity.XHTTPSettings{
						Path: "/wp-json/wc/store/v1/cart",
						Host: "yandex.ru",
						Mode: "auto",
					},
				},
				Options: []entity.ProxyOption{
					{Key: "packet-encoding", Type: entity.ProxyOptionString, Value: "xudp"},
					{Key: "xhttp-opts.x-padding-bytes", Type: entity.ProxyOptionString, Value: "100-1000"},
					{Key: "xhttp-opts.reuse-settings.max-concurrency", Type: entity.ProxyOptionString, Value: "16-32"},
					{Key: "xhttp-opts.reuse-settings.h-max-request-times", Type: entity.ProxyOptionString, Value: "600-900"},
					{Key: "xhttp-opts.reuse-settings.h-max-reusable-secs", Type: entity.ProxyOptionString, Value: "1800-3000"},
					{Key: "xhttp-opts.reuse-settings.h-keep-alive-period", Type: entity.ProxyOptionInt, Value: "0"},
				},
			}}},
			opts: Options{},
			wantYAML: `
proxies:
  - name: kz1-xhttp-reality
    type: vless
    server: kz1.example
    port: 443
    uuid: 11111111-1111-1111-1111-111111111111
    udp: true
    network: xhttp
    packet-encoding: xudp
    tls: true
    servername: yandex.ru
    client-fingerprint: firefox
    reality-opts:
      public-key: PBK
      short-id: 9f6abb
      support-x25519mlkem768: true
    xhttp-opts:
      mode: auto
      host: yandex.ru
      path: /wp-json/wc/store/v1/cart
      x-padding-bytes: 100-1000
      reuse-settings:
        max-concurrency: 16-32
        h-max-request-times: 600-900
        h-max-reusable-secs: 1800-3000
        h-keep-alive-period: 0
proxy-groups: []
rules: []
`,
		},
		{
			name: "success.hysteria2_custom_options",
			sub: &entity.Subscriber{Proxies: []entity.Proxy{{
				Name: "hy2-custom", InboundID: 2,
				Hysteria2: &entity.Hysteria2Proxy{
					Server: "ru1.example", Port: 443, Password: "pw", SNI: "ru1.example",
				},
				Options: []entity.ProxyOption{
					{Key: "ports", Type: entity.ProxyOptionString, Value: "20000-30000"},
					{Key: "hop-interval", Type: entity.ProxyOptionInt, Value: "30"},
					{Key: "skip-cert-verify", Type: entity.ProxyOptionBool, Value: "true"},
				},
			}}},
			opts: Options{},
			wantYAML: `
proxies:
  - name: hy2-custom
    type: hysteria2
    udp: true
    server: ru1.example
    port: 443
    password: pw
    sni: ru1.example
    ports: 20000-30000
    hop-interval: 30
    skip-cert-verify: true
proxy-groups: []
rules: []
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
