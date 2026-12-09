package render

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/mihomo"
	"github.com/postlog/subgen/internal/utils"
)

func TestRenderAllProxies(t *testing.T) {
	tt := []struct {
		name     string
		sub      *entity.Subscriber
		aliases  map[int64]string
		wantYAML string
	}{
		{
			name: "success.vless_and_hysteria2_with_alias",
			sub: &entity.Subscriber{
				SubID: "abc",
				Proxies: []entity.Proxy{
					{Name: "smart-NL2", InboundID: 30, VLESS: &entity.VLESSProxy{
						Server: "nl2.example", Port: 35740, UUID: uuidNL2smart, Network: "tcp",
						Security: "reality", PublicKey: "PBK", ShortID: "sid", ServerName: "www.sony.com", Fingerprint: "chrome",
					}},
					{Name: "RU1-hy2", InboundID: 40, Hysteria2: &entity.Hysteria2Proxy{
						Server: "ru1.example", Port: 443,
						Password: "pw", Obfs: "salamander", ObfsPassword: "obfs",
						SNI: "ru1.example", Up: "50 Mbps", Down: "100 Mbps",
					}},
				},
			},
			aliases: map[int64]string{30: "Netherlands"},
			wantYAML: `
proxies:
  - name: Netherlands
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
`,
		},
		{
			name: "success.xhttp_reality_padding_reuse_xudp_and_hy2_options",
			sub: &entity.Subscriber{
				SubID: "opts",
				Proxies: []entity.Proxy{
					{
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
							{Key: "xhttp-opts.reuse-settings.h-keep-alive-period", Type: entity.ProxyOptionInt, Value: "0"},
						},
					},
					{
						Name: "hy2-custom", InboundID: 2,
						Hysteria2: &entity.Hysteria2Proxy{
							Server: "ru1.example", Port: 443, Password: "pw", SNI: "ru1.example",
						},
						Options: []entity.ProxyOption{
							{Key: "ports", Type: entity.ProxyOptionString, Value: "20000-30000"},
							{Key: "hop-interval", Type: entity.ProxyOptionInt, Value: "30"},
							{Key: "skip-cert-verify", Type: entity.ProxyOptionBool, Value: "true"},
						},
					},
				},
			},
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
        h-keep-alive-period: 0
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
`,
		},
		{
			name: "success.empty_returns_direct_fallback",
			sub:  &entity.Subscriber{SubID: "empty"},
			wantYAML: `
proxies:
  - name: __subgen_empty__
    type: direct
    udp: true
`,
		},
	}

	t.Parallel()

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			out, err := RenderAllProxies(tc.sub, tc.aliases)
			require.NoError(t, err)

			var got, want map[string]any
			require.NoError(t, yaml.Unmarshal(out, &got))
			require.NoError(t, yaml.Unmarshal([]byte(tc.wantYAML), &want))

			assert.Equal(t, want, got)
		})
	}
}

func TestRenderGroupProxies(t *testing.T) {
	tt := []struct {
		name      string
		sub       *entity.Subscriber
		group     mihomo.ProxyGroup
		aliases   map[int64]string
		wantFound bool
		wantYAML  string
	}{
		{
			name: "notfound.no_inbound_members",
			sub:  fullSub(),
			group: mihomo.ProxyGroup{
				ID:      1,
				Name:    "StaticOnly",
				Type:    mihomo.GroupSelect,
				Members: []mihomo.PolicyRef{{Kind: mihomo.PolicyDirect}},
			},
			wantFound: false,
		},
		{
			// Preserves exact operator member order (DIRECT, 20, 10) for ordered groups,
			// deduplicates repeated inbound IDs, skips missing inbound 999, and applies aliases.
			name: "success.preserves_order_and_aliases",
			sub:  fullSub(),
			group: mihomo.ProxyGroup{
				ID:   2,
				Name: "Ordered",
				Type: mihomo.GroupSelect,
				Members: []mihomo.PolicyRef{
					{Kind: mihomo.PolicyDirect, Alias: "No VPN"},
					{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr[int64](20)},
					{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr[int64](999)},
					{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr[int64](10), Alias: "Member NL2"},
					{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr[int64](20)},
					{Kind: mihomo.PolicyReject},
				},
			},
			aliases:   map[int64]string{20: "Moscow"},
			wantFound: true,
			wantYAML: `
proxies:
  - name: No VPN
    type: direct
    udp: true
  - name: Moscow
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
  - name: Member NL2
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
  - name: REJECT
    type: reject
`,
		},
		{
			// Leading DIRECT before a static-only group stays in static proxies:, while
			// trailing inbound and DIRECT live inside the group provider.
			name: "success.static_prefix_excluded_trailing_direct_included",
			sub:  fullSub(),
			group: mihomo.ProxyGroup{
				ID:   4,
				Name: "Mixed",
				Type: mihomo.GroupFallback,
				Members: []mihomo.PolicyRef{
					{Kind: mihomo.PolicyDirect, Alias: "Lead Direct"},
					{Kind: mihomo.PolicyGroup, GroupID: utils.Ptr[int64](1)},
					{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr[int64](20)},
					{Kind: mihomo.PolicyDirect, Alias: "Tail Direct"},
				},
			},
			aliases:   map[int64]string{20: "Moscow"},
			wantFound: true,
			wantYAML: `
proxies:
  - name: Moscow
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
  - name: Tail Direct
    type: direct
    udp: true
`,
		},
		{
			name: "success.no_matching_inbounds_returns_direct_fallback",
			sub:  &entity.Subscriber{SubID: "revoked"},
			group: mihomo.ProxyGroup{
				ID:   3,
				Name: "Auto",
				Type: mihomo.GroupURLTest,
				Members: []mihomo.PolicyRef{
					{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr[int64](10)},
				},
			},
			wantFound: true,
			wantYAML: `
proxies:
  - name: __subgen_empty__
    type: direct
    udp: true
`,
		},
	}

	t.Parallel()

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			out, found, err := RenderGroupProxies(tc.sub, tc.group, tc.aliases)
			require.NoError(t, err)
			require.Equal(t, tc.wantFound, found)

			if !tc.wantFound {
				assert.Nil(t, out)
				return
			}

			var got, want map[string]any
			require.NoError(t, yaml.Unmarshal(out, &got))
			require.NoError(t, yaml.Unmarshal([]byte(tc.wantYAML), &want))

			assert.Equal(t, want, got)
		})
	}
}

func TestRenderInboundProxy(t *testing.T) {
	tt := []struct {
		name      string
		sub       *entity.Subscriber
		inboundID int64
		aliases   map[int64]string
		wantYAML  string
	}{
		{
			name:      "success.found_with_alias",
			sub:       fullSub(),
			inboundID: 20,
			aliases:   map[int64]string{20: "Moscow"},
			wantYAML: `
proxies:
  - name: Moscow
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
`,
		},
		{
			name:      "success.revoked_returns_direct_fallback",
			sub:       fullSub(),
			inboundID: 999,
			wantYAML: `
proxies:
  - name: __subgen_empty__
    type: direct
    udp: true
`,
		},
	}

	t.Parallel()

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			out, err := RenderInboundProxy(tc.sub, tc.inboundID, tc.aliases)
			require.NoError(t, err)

			var got, want map[string]any
			require.NoError(t, yaml.Unmarshal(out, &got))
			require.NoError(t, yaml.Unmarshal([]byte(tc.wantYAML), &want))

			assert.Equal(t, want, got)
		})
	}
}
