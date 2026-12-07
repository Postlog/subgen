package render

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/postlog/subgen/internal/entity"
)

func TestPrepared_DeliveryDigest(t *testing.T) {
	t.Parallel()

	opts := fullOptions()
	opts.HideGlobal = true
	opts.BlockUnsupportedUDP = true
	opts.InboundAliases = map[int64]string{30: "Smart Alias"}

	prepared, err := Prepare(opts)
	require.NoError(t, err)

	sub := fullSub()
	body, want, err := prepared.RenderWithDigest(sub, "Freedom alice", "freedom_alice.yaml", 24)
	require.NoError(t, err)

	rendered, err := Render(sub, opts)
	require.NoError(t, err)
	assert.Equal(t, rendered, body)

	// Fast digest without YAML encoding must match RenderWithDigest byte-for-byte.
	got := prepared.DeliveryDigest(sub, "Freedom alice", "freedom_alice.yaml", 24)
	assert.Equal(t, want, got)

	// Repeated calls with a different subscriber must not mutate Prepared state.
	other := fullSub()
	other.Proxies = other.Proxies[:1]
	other.Proxies[0].VLESS.Port = 9999

	_, otherWant, err := prepared.RenderWithDigest(other, "Freedom bob", "freedom_bob.yaml", 24)
	require.NoError(t, err)

	otherGot := prepared.DeliveryDigest(other, "Freedom bob", "freedom_bob.yaml", 24)
	assert.Equal(t, otherWant, otherGot)
	assert.NotEqual(t, got, otherGot)

	// Calling again for the first subscriber still produces the original digest.
	again := prepared.DeliveryDigest(sub, "Freedom alice", "freedom_alice.yaml", 24)
	assert.Equal(t, got, again)

	// Any subscriber proxy or profile metadata mutation changes the digest.
	tt := []struct {
		name           string
		mutateSub      func(s *entity.Subscriber)
		title          string
		filename       string
		updateInterval int
	}{
		{
			name:           "port_changed",
			mutateSub:      func(s *entity.Subscriber) { s.Proxies[0].VLESS.Port = 44444 },
			title:          "Freedom alice",
			filename:       "freedom_alice.yaml",
			updateInterval: 24,
		},
		{
			name:           "udp_changed",
			mutateSub:      func(s *entity.Subscriber) { s.Proxies[0].UDPDisabled = true },
			title:          "Freedom alice",
			filename:       "freedom_alice.yaml",
			updateInterval: 24,
		},
		{
			name: "uuid_changed",
			mutateSub: func(s *entity.Subscriber) {
				s.Proxies[0].VLESS.UUID = uuid.MustParse("99999999-9999-9999-9999-999999999999")
			},
			title:          "Freedom alice",
			filename:       "freedom_alice.yaml",
			updateInterval: 24,
		},
		{
			name: "xhttp_path_changed",
			mutateSub: func(s *entity.Subscriber) {
				s.Proxies[0].VLESS.Network = entity.NetworkXHTTP
				s.Proxies[0].VLESS.XHTTP.Path = "/v2"
			},
			title:          "Freedom alice",
			filename:       "freedom_alice.yaml",
			updateInterval: 24,
		},
		{
			name: "custom_option_changed",
			mutateSub: func(s *entity.Subscriber) {
				s.Proxies[0].Options = []entity.ProxyOption{{Key: "packet-encoding", Type: entity.ProxyOptionString, Value: "xudp"}}
			},
			title:          "Freedom alice",
			filename:       "freedom_alice.yaml",
			updateInterval: 24,
		},
		{
			name:           "title_changed",
			title:          "Freedom2 alice",
			filename:       "freedom_alice.yaml",
			updateInterval: 24,
		},
		{
			name:           "filename_changed",
			title:          "Freedom alice",
			filename:       "other_alice.yaml",
			updateInterval: 24,
		},
		{
			name:           "interval_changed",
			title:          "Freedom alice",
			filename:       "freedom_alice.yaml",
			updateInterval: 12,
		},
	}

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			s := fullSub()
			if tc.mutateSub != nil {
				tc.mutateSub(s)
			}

			d := prepared.DeliveryDigest(s, tc.title, tc.filename, tc.updateInterval)
			assert.NotEqual(t, got, d)
		})
	}

	// Config-level static changes (BaseYAML, PublicBase, ConfigID) must also change the digest.
	staticCases := []struct {
		name   string
		mutate func(o *Options)
	}{
		{name: "base_yaml_changed", mutate: func(o *Options) { o.BaseYAML += "\nallow-lan: true\n" }},
		{name: "public_base_changed", mutate: func(o *Options) { o.PublicBase = "https://other.example:2097" }},
		{name: "config_id_changed", mutate: func(o *Options) { o.ConfigID = 99 }},
	}

	for _, tc := range staticCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			o := opts
			tc.mutate(&o)

			p2, err := Prepare(o)
			require.NoError(t, err)
			assert.NotEqual(t, got, p2.DeliveryDigest(sub, "Freedom alice", "freedom_alice.yaml", 24))
		})
	}
}
