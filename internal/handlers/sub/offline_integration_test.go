//go:build integration

package sub_test

import (
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/postlog/subgen/internal/clients/xui"
	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/handlers/sub"
	"github.com/postlog/subgen/internal/oas"
	"github.com/postlog/subgen/internal/repository/dbtest"
	"github.com/postlog/subgen/internal/repository/nodes"
	"github.com/postlog/subgen/internal/repository/proxies"
	"github.com/postlog/subgen/internal/repository/routing"
	"github.com/postlog/subgen/internal/repository/users"
	"github.com/postlog/subgen/internal/service/fleet"
	nodeService "github.com/postlog/subgen/internal/service/nodes"
	"github.com/postlog/subgen/internal/service/xuipanel"
	"github.com/postlog/subgen/internal/token"
	userUseCase "github.com/postlog/subgen/internal/usecase/users"
)

func TestSubscriptionAfterPanelOutage(t *testing.T) {
	t.Parallel()

	const (
		tcpPanel   = `{"success":true,"obj":[{"id":7,"protocol":"vless","port":443,"enable":true,"streamSettings":{"network":"tcp","security":"tls","tlsSettings":{"serverName":"vpn.test"}},"settings":{"clients":[{"email":"reference","flow":"xtls-rprx-vision"}]}}]}`
		xhttpPanel = `{"success":true,"obj":[{"id":7,"protocol":"vless","port":443,"enable":true,"streamSettings":{"network":"xhttp","security":"tls","tlsSettings":{"serverName":"vpn.test","alpn":["h2"],"settings":{"fingerprint":"chrome"}},"xhttpSettings":{"path":"/xhttp","mode":"stream-one","extra":{"xPaddingBytes":"100-1000","xmux":{"maxConcurrency":"16-32","hKeepAlivePeriod":0}}}}}]}`
	)
	for _, tc := range []struct {
		network  string
		panel    string
		settings entity.VLESSSettings
		options  []entity.ProxyOption
		want     map[string]any
	}{
		{"tcp", tcpPanel, entity.VLESSSettings{Flow: "xtls-rprx-vision", StreamInfo: entity.StreamInfo{Network: "tcp", Security: "tls", SNI: "vpn.test"}}, nil, map[string]any{"flow": "xtls-rprx-vision"}},
		{
			"xhttp", xhttpPanel,
			entity.VLESSSettings{StreamInfo: entity.StreamInfo{Network: "xhttp", Security: "tls", SNI: "vpn.test", ALPN: []string{"h2"}, Fingerprint: "chrome", XHTTP: entity.XHTTPSettings{Path: "/xhttp", Mode: "stream-one"}}},
			[]entity.ProxyOption{
				{Key: "xhttp-opts.x-padding-bytes", Type: entity.ProxyOptionString, Value: "100-1000"},
				{Key: "xhttp-opts.reuse-settings.max-concurrency", Type: entity.ProxyOptionString, Value: "16-32"},
				{Key: "xhttp-opts.reuse-settings.h-keep-alive-period", Type: entity.ProxyOptionInt, Value: "0"},
			},
			map[string]any{"alpn": []any{"h2"}, "client-fingerprint": "chrome", "xhttp-opts": map[string]any{"mode": "stream-one", "path": "/xhttp", "x-padding-bytes": "100-1000", "reuse-settings": map[string]any{"max-concurrency": "16-32", "h-keep-alive-period": 0}}},
		},
	} {
		for _, mode := range []string{"manual", "import"} {
			t.Run(tc.network+"/"+mode, func(t *testing.T) {
				t.Parallel()

				var (
					reads   atomic.Int32
					offline atomic.Bool
				)

				credential := make(chan uuid.UUID, 1)

				panel := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if offline.Load() {
						t.Error("unexpected panel request during subscription delivery")
						w.WriteHeader(http.StatusServiceUnavailable)

						return
					}

					switch r.URL.Path {
					case "/panel/api/server/status":
						_, _ = io.WriteString(w, `{"success":true,"obj":{"panelVersion":"v3.2.6"}}`)
					case "/panel/api/inbounds/list":
						reads.Add(1)

						_, _ = io.WriteString(w, tc.panel)
					case "/panel/api/clients/add":
						var body struct {
							Client struct {
								ID   uuid.UUID
								Flow string
							}
						}
						if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Client.Flow != tc.settings.Flow {
							t.Errorf("unexpected client flow or payload: %v", err)
							w.WriteHeader(400)

							return
						}

						credential <- body.Client.ID

						_, _ = io.WriteString(w, `{"success":true}`)
					default:
						t.Errorf("unexpected path %s", r.URL.Path)
						w.WriteHeader(404)
					}
				}))
				defer panel.Close()

				db := dbtest.OpenDB(t)
				nr, ur, rr := nodes.New(db), users.New(db, "test-secret"), routing.New(db)
				xc := xuipanel.New(xui.New())

				n := entity.Node{
					Name: "KZ1", VPNHost: "edge.test", PanelBaseURL: panel.URL, PanelBasePath: "/", Token: "test",
					Inbounds: []entity.Inbound{{Name: "smart", Port: 443, Kind: entity.InboundKindVLESS}},
				}
				if mode == "manual" {
					n.Inbounds[0].VLESS = &tc.settings
					n.Inbounds[0].Options = tc.options
				}

				ctx := t.Context()
				fleetSvc := fleet.New(xc, nr, ur)
				svc := nodeService.New(nr, xc, fleetSvc, proxies.New(db))
				id, err := svc.Save(ctx, n)
				require.NoError(t, err)

				if mode == "manual" {
					require.Zero(t, reads.Load())
				} else {
					require.EqualValues(t, 1, reads.Load())
				}

				stored, err := nr.Get(ctx, id)
				require.NoError(t, err)

				in := stored.Inbounds[0]
				u, err := userUseCase.New(ur, nr, xc, fleetSvc).CreateUser(ctx, entity.UserCreateParams{Name: "test", InboundIDs: []int64{in.ID}})
				require.NoError(t, err)
				offline.Store(true)

				stored.Inbounds[0].VLESS = nil
				stored.Token = ""
				_, err = svc.Save(ctx, *stored)
				require.NoError(t, err)

				tok := token.Make("test-secret", u.SubID)
				h := sub.New(ur, fleetSvc, map[entity.ConfigKind]sub.EngineRenderer{entity.ConfigKindMihomo: sub.NewMihomoRenderer(rr, "")})
				res, err := h.Sub(ctx, oas.SubParams{Kind: "mihomo", Token: tok})
				require.NoError(t, err)

				response := res.(*oas.SubOKHeaders)
				require.False(t, response.SubscriptionUserinfo.Set)

				var profile struct {
					ProxyProviders map[string]struct {
						URL string `yaml:"url"`
					} `yaml:"proxy-providers"`
				}
				require.NoError(t, yaml.NewDecoder(response.Response.Data).Decode(&profile))
				require.Equal(t, "/sub/mihomo/"+tok+"/proxies", profile.ProxyProviders["proxies"].URL)

				proxRes, err := h.SubProxies(ctx, oas.SubProxiesParams{Kind: "mihomo", Token: tok})
				require.NoError(t, err)

				proxResponse := proxRes.(*oas.SubProxiesOKHeaders)

				var proxDoc struct{ Proxies []map[string]any }
				require.NoError(t, yaml.NewDecoder(proxResponse.Response.Data).Decode(&proxDoc))

				var wantUUID uuid.UUID
				select {
				case wantUUID = <-credential:
				default:
					t.Fatal("no panel client was provisioned")
				}

				require.NotEqual(t, uuid.Nil, wantUUID)
				want := map[string]any{"name": "smart", "type": "vless", "server": "edge.test", "port": 443, "uuid": wantUUID.String(), "network": tc.network, "udp": true, "tls": true, "servername": "vpn.test"}
				maps.Copy(want, tc.want)
				require.Equal(t, []map[string]any{want}, proxDoc.Proxies)
			})
		}
	}
}
