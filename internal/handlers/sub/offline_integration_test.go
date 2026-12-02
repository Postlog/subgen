//go:build integration

package sub_test

import (
	"encoding/json"
	"io"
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
	"github.com/postlog/subgen/internal/repository/configs"
	"github.com/postlog/subgen/internal/repository/dbtest"
	"github.com/postlog/subgen/internal/repository/nodes"
	"github.com/postlog/subgen/internal/repository/routing"
	"github.com/postlog/subgen/internal/repository/users"
	"github.com/postlog/subgen/internal/service/fleet"
	nodeService "github.com/postlog/subgen/internal/service/nodes"
	"github.com/postlog/subgen/internal/service/provisioning"
	"github.com/postlog/subgen/internal/token"
)

func TestSubscriptionAfterPanelOutage(t *testing.T) {
	t.Parallel()
	for _, mode := range []string{"manual", "import"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			var reads atomic.Int32
			var offline atomic.Bool
			credential := make(chan uuid.UUID, 1)
			panel := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if offline.Load() {
					t.Error("unexpected panel request during subscription delivery")
					w.WriteHeader(http.StatusServiceUnavailable)
					return
				}
				switch r.URL.Path {
				case "/panel/api/inbounds/list":
					reads.Add(1)
					_, _ = io.WriteString(w, `{"success":true,"obj":[{"id":7,"protocol":"vless","port":443,"enable":true,"streamSettings":{"network":"tcp","security":"tls","tlsSettings":{"serverName":"vpn.test"}},"settings":{"clients":[{"email":"reference","flow":"xtls-rprx-vision"}]}}]}`)
				case "/panel/api/clients/add":
					var body struct {
						Client struct {
							ID   uuid.UUID
							Flow string
						}
					}
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Client.Flow != "xtls-rprx-vision" {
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
			nr, ur, rr := nodes.New(db), users.New(db), routing.New(db)
			xc := xui.New()
			n := entity.Node{Name: "KZ1", VPNHost: "edge.test", PanelBaseURL: panel.URL, PanelBasePath: "/", Token: "test",
				Inbounds: []entity.Inbound{{Name: "smart", Port: 443, Kind: entity.InboundKindVLESS}}}
			if mode == "manual" {
				n.Inbounds[0].VLESS = &entity.VLESSSettings{Flow: "xtls-rprx-vision", StreamInfo: entity.StreamInfo{Network: "tcp", Security: "tls", SNI: "vpn.test"}}
			}
			ctx := t.Context()
			svc := nodeService.New(nr, xc)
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
			u, err := provisioning.New(ur, nr, xc).CreateUser(ctx, entity.UserCreateParams{Name: "test", InboundIDs: []int64{in.ID}})
			require.NoError(t, err)
			offline.Store(true)
			stored.Inbounds[0].VLESS = nil
			stored.Token = ""
			_, err = svc.Save(ctx, *stored)
			require.NoError(t, err)
			h := sub.New(ur, fleet.New(xc, nr, ur), configs.New(db, rr), map[entity.ConfigKind]sub.EngineRenderer{entity.ConfigKindMihomo: sub.NewMihomoRenderer(rr, "")}, "test-secret")
			res, err := h.Sub(ctx, oas.SubParams{Kind: "mihomo", Token: token.Make("test-secret", u.SubID)})
			require.NoError(t, err)
			response := res.(*oas.SubOKHeaders)
			require.False(t, response.SubscriptionUserinfo.Set)
			var profile struct{ Proxies []map[string]any }
			require.NoError(t, yaml.NewDecoder(response.Response.Data).Decode(&profile))
			var wantUUID uuid.UUID
			select {
			case wantUUID = <-credential:
			default:
				t.Fatal("no panel client was provisioned")
			}
			require.NotEqual(t, uuid.Nil, wantUUID)
			require.Equal(t, []map[string]any{{"name": "smart", "type": "vless", "server": "edge.test", "port": 443, "uuid": wantUUID.String(), "flow": "xtls-rprx-vision", "network": "tcp", "udp": true, "tls": true, "servername": "vpn.test"}}, profile.Proxies)
		})
	}
}
