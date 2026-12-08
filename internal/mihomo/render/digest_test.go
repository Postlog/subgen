package render

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/mihomo"
	"github.com/postlog/subgen/internal/utils"
)

func TestPrepared_DeliveryDigest(t *testing.T) {
	t.Parallel()

	opts := fullOptions()
	opts.HideGlobal = true
	opts.BlockUnsupportedUDP = true
	opts.ProxiesInterval = 3600
	// Include a no-resolve rule targeting a group so BlockUnsupportedUDP emits sub-rules.
	opts.Rules = append([]mihomo.RoutingRule{{
		Type:      mihomo.RuleIPCIDR,
		Value:     utils.Ptr("10.0.0.0/8"),
		NoResolve: utils.Ptr(true),
		Target:    &mihomo.PolicyRef{Kind: mihomo.PolicyGroup, GroupID: utils.Ptr[int64](2)},
	}}, opts.Rules...)

	prepared, err := Prepare(opts)
	require.NoError(t, err)

	sub := fullSub()
	sub.Proxies = append(sub.Proxies, entity.Proxy{
		Name: "hy2-CN", InboundID: 40,
		Hysteria2: &entity.Hysteria2Proxy{Server: "cn.example", Port: 443, Password: "pw", SNI: "cn.example"},
	})

	const tok = "tok123"

	opts.Token = tok

	body, want, err := prepared.RenderWithDigest(sub, tok, "Freedom alice", "freedom_alice.yaml", 24)
	require.NoError(t, err)

	rendered, err := Render(sub, opts)
	require.NoError(t, err)
	assert.Equal(t, rendered, body)
	assert.Contains(t, string(body), "sub-rules:")

	// Fast digest without YAML encoding must match RenderWithDigest byte-for-byte.
	got := prepared.DeliveryDigest(sub, tok, "Freedom alice", "freedom_alice.yaml", 24)
	assert.Equal(t, want, got)

	// Repeated calls with a different subscriber must not mutate Prepared state.
	other := fullSub()
	other.Proxies = other.Proxies[:1]

	_, otherWant, err := prepared.RenderWithDigest(other, "tok456", "Freedom bob", "freedom_bob.yaml", 24)
	require.NoError(t, err)

	otherGot := prepared.DeliveryDigest(other, "tok456", "Freedom bob", "freedom_bob.yaml", 24)
	assert.Equal(t, otherWant, otherGot)
	assert.NotEqual(t, got, otherGot)

	// Calling again for the first subscriber still produces the original digest.
	again := prepared.DeliveryDigest(sub, tok, "Freedom alice", "freedom_alice.yaml", 24)
	assert.Equal(t, got, again)

	// Live-delivered proxy mutations (port, UDP flag, UUID, transport, options, password)
	// are served through /proxies* and MUST NOT invalidate the main /sub delivery digest.
	liveUnchanged := []struct {
		name      string
		mutateSub func(s *entity.Subscriber)
	}{
		{name: "port_changed", mutateSub: func(s *entity.Subscriber) { s.Proxies[0].VLESS.Port = 44444 }},
		{name: "udp_changed", mutateSub: func(s *entity.Subscriber) { s.Proxies[0].UDPDisabled = true }},
		{name: "uuid_changed", mutateSub: func(s *entity.Subscriber) {
			s.Proxies[0].VLESS.UUID = uuid.MustParse("99999999-9999-9999-9999-999999999999")
		}},
		{name: "xhttp_path_changed", mutateSub: func(s *entity.Subscriber) {
			s.Proxies[0].VLESS.Network = entity.NetworkXHTTP
			s.Proxies[0].VLESS.XHTTP.Path = "/v2"
		}},
		{name: "custom_option_changed", mutateSub: func(s *entity.Subscriber) {
			s.Proxies[0].Options = []entity.ProxyOption{{Key: "packet-encoding", Type: entity.ProxyOptionString, Value: "xudp"}}
		}},
		{name: "hysteria2_password_changed", mutateSub: func(s *entity.Subscriber) { s.Proxies[3].Hysteria2.Password = "pw2" }},
	}

	for _, tc := range liveUnchanged {
		t.Run("live_unchanged_"+tc.name, func(t *testing.T) {
			t.Parallel()

			s := fullSub()
			s.Proxies = append(s.Proxies, entity.Proxy{
				Name: "hy2-CN", InboundID: 40,
				Hysteria2: &entity.Hysteria2Proxy{Server: "cn.example", Port: 443, Password: "pw", SNI: "cn.example"},
			})
			tc.mutateSub(s)

			assert.Equal(t, got, prepared.DeliveryDigest(s, tok, "Freedom alice", "freedom_alice.yaml", 24))
		})
	}

	// Changes affecting the rendered /sub YAML (direct-inbound rule availability, token,
	// or profile headers) MUST change the digest.
	tt := []struct {
		name           string
		mutateSub      func(s *entity.Subscriber)
		token          string
		title          string
		filename       string
		updateInterval int
	}{
		{
			// Removing inbound 30 drops the direct PolicyInbound rule + _inbound_30 wrapper.
			name:           "direct_rule_inbound_removed",
			mutateSub:      func(s *entity.Subscriber) { s.Proxies = s.Proxies[1:] },
			token:          tok,
			title:          "Freedom alice",
			filename:       "freedom_alice.yaml",
			updateInterval: 24,
		},
		{
			name:           "token_changed",
			token:          "other-tok",
			title:          "Freedom alice",
			filename:       "freedom_alice.yaml",
			updateInterval: 24,
		},
		{
			name:           "title_changed",
			token:          tok,
			title:          "Freedom2 alice",
			filename:       "freedom_alice.yaml",
			updateInterval: 24,
		},
		{
			name:           "filename_changed",
			token:          tok,
			title:          "Freedom alice",
			filename:       "other_alice.yaml",
			updateInterval: 24,
		},
		{
			name:           "interval_changed",
			token:          tok,
			title:          "Freedom alice",
			filename:       "freedom_alice.yaml",
			updateInterval: 12,
		},
	}

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			s := fullSub()
			s.Proxies = append(s.Proxies, entity.Proxy{
				Name: "hy2-CN", InboundID: 40,
				Hysteria2: &entity.Hysteria2Proxy{Server: "cn.example", Port: 443, Password: "pw", SNI: "cn.example"},
			})

			if tc.mutateSub != nil {
				tc.mutateSub(s)
			}

			d := prepared.DeliveryDigest(s, tc.token, tc.title, tc.filename, tc.updateInterval)
			assert.NotEqual(t, got, d)
		})
	}

	// Config-level static and flag changes must also change the digest.
	configCases := []struct {
		name   string
		mutate func(o *Options)
	}{
		{name: "base_yaml_changed", mutate: func(o *Options) { o.BaseYAML += "\nallow-lan: true\n" }},
		{name: "public_base_changed", mutate: func(o *Options) { o.PublicBase = "https://other.example:2097" }},
		{name: "config_id_changed", mutate: func(o *Options) { o.ConfigID = 99 }},
		{name: "hide_global_changed", mutate: func(o *Options) { o.HideGlobal = false }},
		{name: "block_udp_changed", mutate: func(o *Options) { o.BlockUnsupportedUDP = false }},
		{name: "proxies_interval_changed", mutate: func(o *Options) { o.ProxiesInterval = 600 }},
	}

	for _, tc := range configCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			o := opts
			tc.mutate(&o)

			p2, err := Prepare(o)
			require.NoError(t, err)
			assert.NotEqual(t, got, p2.DeliveryDigest(sub, tok, "Freedom alice", "freedom_alice.yaml", 24))
		})
	}

	// Comment-only changes or stripped generated keys in BaseYAML produce the same digest.
	t.Run("cosmetic_base_yaml_keeps_digest", func(t *testing.T) {
		t.Parallel()

		o := opts
		o.BaseYAML = "# leading comment\n" + o.BaseYAML + "\nproxies:\n  - name: ignored\n"

		p2, err := Prepare(o)
		require.NoError(t, err)
		assert.Equal(t, got, p2.DeliveryDigest(sub, tok, "Freedom alice", "freedom_alice.yaml", 24))
	})

	// Authored rule-providers embed the subscriber token in their URL, so changing token
	// or provider metadata changes the digest while live-only matcher edits do not.
	t.Run("authored_provider_token_and_metadata_vs_live_matchers", func(t *testing.T) {
		t.Parallel()

		o := opts
		o.Providers = append([]mihomo.RuleProvider(nil), opts.Providers...)
		o.Providers = append(o.Providers, mihomo.RuleProvider{
			ID: 77, Name: "own", Source: mihomo.RuleProviderAuthored, Behavior: "classical", Format: "text", Interval: 1800,
			Matchers: []mihomo.RoutingRule{{Type: mihomo.RuleDomain, Value: utils.Ptr("a.example")}},
		})

		p1, err := Prepare(o)
		require.NoError(t, err)

		_, d1, err := p1.RenderWithDigest(sub, tok, "Freedom alice", "freedom_alice.yaml", 24)
		require.NoError(t, err)
		assert.Equal(t, d1, p1.DeliveryDigest(sub, tok, "Freedom alice", "freedom_alice.yaml", 24))
		assert.NotEqual(t, d1, p1.DeliveryDigest(sub, "other-token", "Freedom alice", "freedom_alice.yaml", 24))

		oLive := o
		oLive.Providers = append([]mihomo.RuleProvider(nil), o.Providers...)
		oLive.Providers[len(oLive.Providers)-1].Matchers = append(oLive.Providers[len(oLive.Providers)-1].Matchers,
			mihomo.RoutingRule{Type: mihomo.RuleDomain, Value: utils.Ptr("b.example")})

		pLive, err := Prepare(oLive)
		require.NoError(t, err)
		assert.Equal(t, d1, pLive.DeliveryDigest(sub, tok, "Freedom alice", "freedom_alice.yaml", 24))

		oMeta := o
		oMeta.Providers = append([]mihomo.RuleProvider(nil), o.Providers...)
		oMeta.Providers[len(oMeta.Providers)-1].Interval = 600

		pMeta, err := Prepare(oMeta)
		require.NoError(t, err)
		assert.NotEqual(t, d1, pMeta.DeliveryDigest(sub, tok, "Freedom alice", "freedom_alice.yaml", 24))
	})

	t.Run("rematch_udp_guard_proxies_affect_digest", func(t *testing.T) {
		t.Parallel()

		o := opts
		o.BlockUnsupportedUDP = true

		o.Groups = append([]mihomo.ProxyGroup(nil), opts.Groups...)
		o.Groups = append(o.Groups, mihomo.ProxyGroup{
			ID: 55, Name: "PassToggle", Type: mihomo.GroupSelect,
			Members: []mihomo.PolicyRef{
				{Kind: mihomo.PolicyPass, Alias: "Off"},
				{Kind: mihomo.PolicyGroup, GroupID: utils.Ptr(int64(1)), Alias: "On"},
			},
		})

		pOn, err := Prepare(o)
		require.NoError(t, err)

		_, dOn, err := pOn.RenderWithDigest(sub, tok, "Freedom alice", "freedom_alice.yaml", 24)
		require.NoError(t, err)
		assert.Equal(t, dOn, pOn.DeliveryDigest(sub, tok, "Freedom alice", "freedom_alice.yaml", 24))

		oOff := o
		oOff.BlockUnsupportedUDP = false
		pOff, err := Prepare(oOff)
		require.NoError(t, err)
		assert.NotEqual(t, dOn, pOff.DeliveryDigest(sub, tok, "Freedom alice", "freedom_alice.yaml", 24))

		oRenamed := o
		oRenamed.Groups = append([]mihomo.ProxyGroup(nil), o.Groups...)
		oRenamed.Groups[len(oRenamed.Groups)-1].Members = []mihomo.PolicyRef{
			{Kind: mihomo.PolicyPass, Alias: "Off"},
			{Kind: mihomo.PolicyGroup, GroupID: utils.Ptr(int64(1)), Alias: "OnRenamed"},
		}
		pRenamed, err := Prepare(oRenamed)
		require.NoError(t, err)
		assert.NotEqual(t, dOn, pRenamed.DeliveryDigest(sub, tok, "Freedom alice", "freedom_alice.yaml", 24))

		oRetargeted := o
		oRetargeted.Groups = append([]mihomo.ProxyGroup(nil), o.Groups...)
		oRetargeted.Groups = append(oRetargeted.Groups, mihomo.ProxyGroup{
			ID: 56, Name: "OtherTarget", Type: mihomo.GroupSelect,
			Members: []mihomo.PolicyRef{{Kind: mihomo.PolicyDirect}},
		})
		oRetargeted.Groups[len(oRetargeted.Groups)-2].Members = []mihomo.PolicyRef{
			{Kind: mihomo.PolicyPass, Alias: "Off"},
			{Kind: mihomo.PolicyGroup, GroupID: utils.Ptr(int64(56)), Alias: "On"},
		}
		pRetargeted, err := Prepare(oRetargeted)
		require.NoError(t, err)
		assert.NotEqual(t, dOn, pRetargeted.DeliveryDigest(sub, tok, "Freedom alice", "freedom_alice.yaml", 24))
	})
}
