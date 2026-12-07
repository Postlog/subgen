package xui

import (
	"context"
	"io"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/postlog/subgen/internal/entity"
)

func TestClient_ListInbounds(t *testing.T) {
	t.Parallel()

	clientUUID := uuid.MustParse("11111111-1111-4111-8111-111111111111")

	// One inbound; settings + streamSettings arrive as JSON-encoded *strings*
	// (3x-ui quirk) so this also exercises decode()/unwrapJSON.
	const okBody = `{"success":true,"msg":"","obj":[{"id":1,"port":443,"remark":"in-443","enable":true,"settings":"{\"clients\":[{\"id\":\"11111111-1111-4111-8111-111111111111\",\"email\":\"alice\",\"flow\":\"vision\",\"subId\":\"sub1\",\"enable\":true}]}","streamSettings":"{\"network\":\"tcp\",\"security\":\"reality\",\"realitySettings\":{\"serverNames\":[\"example.com\"],\"shortIds\":[\"ab\"],\"settings\":{\"publicKey\":\"PK\",\"fingerprint\":\"chrome\"}}}","clientStats":[{"email":"alice","uuid":"11111111-1111-4111-8111-111111111111","subId":"sub1","up":10,"down":20,"total":0,"expiryTime":0,"enable":true}]}]}`

	tt := []struct {
		name   string
		status int
		body   string

		result  []entity.PanelInbound
		wantErr bool
	}{
		{
			name: "success", status: http.StatusOK, body: okBody,
			result: []entity.PanelInbound{{
				ID:     1,
				Port:   443,
				Remark: "in-443",
				Enable: true,
				Stream: entity.StreamInfo{
					Network:           "tcp",
					Security:          "reality",
					PublicKey:         "PK",
					ShortID:           "ab",
					ServerName:        "example.com",
					Fingerprint:       "chrome",
					ManagedOptionKeys: managedPanelOptionKeys(),
				},
				Clients: []entity.PanelClient{
					{UUID: clientUUID, Email: "alice", Flow: "vision", SubID: "sub1"},
				},
				Stats: []entity.PanelClientStat{
					{Email: "alice", UUID: clientUUID, SubID: "sub1", Up: 10, Down: 20, Enable: true},
				},
			}},
		},
		{
			name: "success.tls_xhttp_fingerprint", status: http.StatusOK,
			body: `{"success":true,"obj":[{"id":2,"port":28443,"remark":"xhttp-h2","enable":true,"settings":{"clients":[]},"streamSettings":{"network":"xhttp","security":"tls","tlsSettings":{"serverName":"kz1.example","alpn":["h2"],"settings":{"fingerprint":"chrome"}},"xhttpSettings":{"path":"/xhttp","mode":"stream-one"}}}]}`,
			result: []entity.PanelInbound{{
				ID:     2,
				Port:   28443,
				Remark: "xhttp-h2",
				Enable: true,
				Stream: entity.StreamInfo{
					Network:           entity.NetworkXHTTP,
					Security:          "tls",
					SNI:               "kz1.example",
					ALPN:              []string{"h2"},
					Fingerprint:       "chrome",
					XHTTP:             entity.XHTTPSettings{Path: "/xhttp", Mode: "stream-one"},
					ManagedOptionKeys: managedPanelOptionKeys(),
				},
			}},
		},
		{
			name: "success.xhttp_reality_extra", status: http.StatusOK,
			body: `{"success":true,"obj":[{"id":3,"port":443,"remark":"xhttp-reality","enable":true,"settings":{"clients":[]},"streamSettings":{"network":"xhttp","security":"reality","realitySettings":{"serverNames":["yandex.ru"],"shortIds":["9f6abb"],"settings":{"publicKey":"PK","fingerprint":"firefox"}},"xhttpSettings":{"path":"/wp-json/wc/store/v1/cart","host":"yandex.ru","mode":"auto","extra":{"xPaddingBytes":"100-1000","xmux":{"maxConcurrency":"16-32","maxConnections":0,"hMaxRequestTimes":"600-900","hMaxReusableSecs":"1800-3000","hKeepAlivePeriod":0}}}}}]}`,
			result: []entity.PanelInbound{{
				ID:     3,
				Port:   443,
				Remark: "xhttp-reality",
				Enable: true,
				Stream: entity.StreamInfo{
					Network:     entity.NetworkXHTTP,
					Security:    "reality",
					PublicKey:   "PK",
					ShortID:     "9f6abb",
					ServerName:  "yandex.ru",
					Fingerprint: "firefox",
					XHTTP: entity.XHTTPSettings{
						Path: "/wp-json/wc/store/v1/cart",
						Host: "yandex.ru",
						Mode: "auto",
					},
					Options: []entity.ProxyOption{
						{Key: "xhttp-opts.x-padding-bytes", Type: entity.ProxyOptionString, Value: "100-1000"},
						{Key: "xhttp-opts.reuse-settings.max-concurrency", Type: entity.ProxyOptionString, Value: "16-32"},
						{Key: "xhttp-opts.reuse-settings.max-connections", Type: entity.ProxyOptionString, Value: "0"},
						{Key: "xhttp-opts.reuse-settings.h-max-request-times", Type: entity.ProxyOptionString, Value: "600-900"},
						{Key: "xhttp-opts.reuse-settings.h-max-reusable-secs", Type: entity.ProxyOptionString, Value: "1800-3000"},
						{Key: "xhttp-opts.reuse-settings.h-keep-alive-period", Type: entity.ProxyOptionInt, Value: "0"},
					},
					ManagedOptionKeys: managedPanelOptionKeys(),
				},
			}},
		},
		{
			name: "success.xhttp_extra_json_string", status: http.StatusOK,
			body: `{"success":true,"obj":[{"id":4,"port":8443,"remark":"xhttp-str","enable":true,"settings":{"clients":[]},"streamSettings":{"network":"xhttp","security":"none","xhttpSettings":{"path":"/api","xPaddingBytes":"10-20","extra":"{\"xPaddingBytes\":\"100-200\",\"xmux\":{\"hKeepAlivePeriod\":30}}"}}}]}`,
			result: []entity.PanelInbound{{
				ID:     4,
				Port:   8443,
				Remark: "xhttp-str",
				Enable: true,
				Stream: entity.StreamInfo{
					Network:  entity.NetworkXHTTP,
					Security: "none",
					XHTTP:    entity.XHTTPSettings{Path: "/api"},
					Options: []entity.ProxyOption{
						{Key: "xhttp-opts.x-padding-bytes", Type: entity.ProxyOptionString, Value: "100-200"},
						{Key: "xhttp-opts.reuse-settings.h-keep-alive-period", Type: entity.ProxyOptionInt, Value: "30"},
					},
					ManagedOptionKeys: managedPanelOptionKeys(),
				},
			}},
		},
		{name: "empty", status: http.StatusOK, body: `{"success":true,"obj":[]}`, result: []entity.PanelInbound{}},
		{name: "error.envelope", status: http.StatusOK, body: `{"success":false,"msg":"boom"}`, wantErr: true},
		{name: "error.parse", status: http.StatusOK, body: `not json`, wantErr: true},
		{name: "error.status", status: http.StatusInternalServerError, body: `{}`, wantErr: true},
	}

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c, tgt := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, "/panel/api/inbounds/list", r.URL.Path)
				assert.Equal(t, "Bearer tok", r.Header.Get("Authorization"))
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			})

			out, err := c.ListInbounds(context.Background(), tgt)
			if tc.wantErr {
				require.Error(t, err)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tc.result, out)
		})
	}
}
