package nodes

import (
	"database/sql"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/postlog/subgen/internal/entity"
)

func TestApplyKindSettings_ReadCompatAndRoundTrip(t *testing.T) {
	t.Parallel()

	t.Run("legacy_null_vless", func(t *testing.T) {
		t.Parallel()

		var in entity.Inbound
		require.NoError(t, applyKindSettings(&in, entity.InboundKindVLESS, sql.NullString{}))
		assert.Equal(t, entity.InboundKindVLESS, in.Kind)
		assert.Nil(t, in.VLESS)
		assert.Empty(t, in.Options)
	})

	t.Run("legacy_pr147_vless_lifts_fields_into_options", func(t *testing.T) {
		t.Parallel()

		raw := `{"Network":"xhttp","Security":"reality","PublicKey":"PK","ShortID":"9f","ServerName":"yandex.ru","Fingerprint":"firefox","PacketEncoding":"xudp","XHTTP":{"Path":"/cart","Host":"yandex.ru","Mode":"auto","XPaddingBytes":"100-1000","Reuse":{"MaxConcurrency":"16-32","MaxConnections":"0","HMaxRequestTimes":"600-900","HMaxReusableSecs":"1800-3000","HKeepAlivePeriod":"0"}},"Flow":""}`

		var in entity.Inbound
		require.NoError(t, applyKindSettings(&in, entity.InboundKindVLESS, sql.NullString{String: raw, Valid: true}))
		require.NotNil(t, in.VLESS)
		assert.Equal(t, "xhttp", in.VLESS.Network)
		assert.Equal(t, "reality", in.VLESS.Security)
		assert.Equal(t, "/cart", in.VLESS.XHTTP.Path)
		assert.Equal(t, []entity.ProxyOption{
			{Key: "packet-encoding", Type: entity.ProxyOptionString, Value: "xudp"},
			{Key: "xhttp-opts.x-padding-bytes", Type: entity.ProxyOptionString, Value: "100-1000"},
			{Key: "xhttp-opts.reuse-settings.max-concurrency", Type: entity.ProxyOptionString, Value: "16-32"},
			{Key: "xhttp-opts.reuse-settings.max-connections", Type: entity.ProxyOptionString, Value: "0"},
			{Key: "xhttp-opts.reuse-settings.h-max-request-times", Type: entity.ProxyOptionString, Value: "600-900"},
			{Key: "xhttp-opts.reuse-settings.h-max-reusable-secs", Type: entity.ProxyOptionString, Value: "1800-3000"},
			{Key: "xhttp-opts.reuse-settings.h-keep-alive-period", Type: entity.ProxyOptionInt, Value: "0"},
		}, in.Options)

		// Re-encoding writes the clean new format without legacy fields.
		kind, encoded := inboundKindSettings(in)
		assert.Equal(t, entity.InboundKindVLESS, kind)
		require.True(t, encoded.Valid)
		assert.NotContains(t, encoded.String, "PacketEncoding")
		assert.NotContains(t, encoded.String, "XPaddingBytes")

		var reloaded entity.Inbound
		require.NoError(t, applyKindSettings(&reloaded, kind, encoded))
		assert.Equal(t, in.VLESS, reloaded.VLESS)
		assert.Equal(t, in.Options, reloaded.Options)
	})

	t.Run("hysteria2_with_options_roundtrip", func(t *testing.T) {
		t.Parallel()

		in := entity.Inbound{
			Kind:      entity.InboundKindHysteria2,
			Hysteria2: &entity.Hysteria2Settings{Password: "pw", SNI: "ru1.example"},
			Options: []entity.ProxyOption{
				{Key: "ports", Type: entity.ProxyOptionString, Value: "20000-30000"},
				{Key: "hop-interval", Type: entity.ProxyOptionInt, Value: "30"},
				{Key: "skip-cert-verify", Type: entity.ProxyOptionBool, Value: "true"},
			},
		}

		kind, encoded := inboundKindSettings(in)
		assert.Equal(t, entity.InboundKindHysteria2, kind)
		require.True(t, encoded.Valid)

		var got entity.Inbound
		require.NoError(t, applyKindSettings(&got, kind, encoded))
		assert.Equal(t, in.Hysteria2, got.Hysteria2)
		assert.Equal(t, in.Options, got.Options)
	})

	t.Run("legacy_vless_clear_options_vs_omitted", func(t *testing.T) {
		t.Parallel()

		// Omitted options (nil) keeps Valid=false so UPDATE COALESCE preserves stored settings.
		_, omitted := inboundKindSettings(entity.Inbound{Kind: entity.InboundKindVLESS})
		assert.False(t, omitted.Valid)

		// Explicit empty slice writes "{}" so UPDATE clears stored options while keeping VLESS nil.
		kind, cleared := inboundKindSettings(entity.Inbound{Kind: entity.InboundKindVLESS, Options: []entity.ProxyOption{}})
		assert.Equal(t, entity.InboundKindVLESS, kind)
		require.True(t, cleared.Valid)

		var got entity.Inbound
		require.NoError(t, applyKindSettings(&got, kind, cleared))
		assert.Nil(t, got.VLESS)
		assert.Empty(t, got.Options)
	})
}
