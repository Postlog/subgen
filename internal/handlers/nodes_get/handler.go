// Package nodes_get implements the nodesGet operation (GET /admin/api/nodes) — the
// node registry for the admin SPA.
package nodes_get

import (
	"context"
	"log/slog"
	"sort"

	"github.com/postlog/subgen/internal/oas"
)

// Handler serves the node registry.
type Handler struct {
	nodes nodesRepo
}

// New builds the handler.
func New(nodes nodesRepo) *Handler { return &Handler{nodes: nodes} }

// NodesGet implements oas.Handler: it lists the fleet nodes with their inbounds.
func (h *Handler) NodesGet(ctx context.Context) (oas.NodesGetRes, error) {
	nodes, err := h.nodes.List(ctx)
	if err != nil {
		slog.Error("handler nodes_get: list nodes failed", "err", err)
		return nil, err
	}

	items := make([]oas.NodesGetOKNodesItem, 0, len(nodes))

	for _, n := range nodes {
		inbounds := make([]oas.NodesGetOKNodesItemInboundsItem, 0, len(n.Inbounds))
		for _, in := range n.Inbounds {
			item := oas.NodesGetOKNodesItemInboundsItem{
				ID: in.ID, Name: in.Name, Port: in.Port,
				UDP:  oas.NewOptBool(in.UDP == nil || *in.UDP),
				Kind: oas.NewOptString(in.Kind), // always explicit
			}
			if in.PublicPort > 0 {
				item.PublicPort = oas.NewOptInt(in.PublicPort)
			}

			if v := in.VLESS; v != nil {
				item.Vless = oas.NewOptVlessSettings(oas.VlessSettings{
					Network: v.Network, Security: v.Security, Flow: oas.NewOptString(v.Flow),
					PublicKey: oas.NewOptString(v.PublicKey),
					ShortId:   oas.NewOptString(v.ShortID), ServerName: oas.NewOptString(v.ServerName),
					Fingerprint: oas.NewOptString(v.Fingerprint), Sni: oas.NewOptString(v.SNI), Alpn: v.ALPN,
					WsPath: oas.NewOptString(v.WSPath), WsHost: oas.NewOptString(v.WSHost), GrpcService: oas.NewOptString(v.GRPCService),
					XhttpPath: oas.NewOptString(v.XHTTP.Path), XhttpHost: oas.NewOptString(v.XHTTP.Host), XhttpMode: oas.NewOptString(v.XHTTP.Mode),
				})
			}

			if in.Hysteria2 != nil {
				item.Hysteria2 = oas.NewOptNodesGetOKNodesItemInboundsItemHysteria2(oas.NodesGetOKNodesItemInboundsItemHysteria2{
					Password:     oas.NewOptString(in.Hysteria2.Password),
					Obfs:         oas.NewOptString(in.Hysteria2.Obfs),
					ObfsPassword: oas.NewOptString(in.Hysteria2.ObfsPassword),
					Sni:          oas.NewOptString(in.Hysteria2.SNI),
					Up:           oas.NewOptString(in.Hysteria2.Up),
					Down:         oas.NewOptString(in.Hysteria2.Down),
				})
			}

			if len(in.Options) > 0 {
				opts := make([]oas.ProxyOption, len(in.Options))
				for i, o := range in.Options {
					t := oas.ProxyOptionType(o.Type)
					if t == "" {
						t = oas.ProxyOptionTypeString
					}

					opts[i] = oas.ProxyOption{Key: o.Key, Type: oas.NewOptProxyOptionType(t), Value: o.Value}
				}

				item.Options = opts
			}

			inbounds = append(inbounds, item)
		}
		// Deterministic order by name.
		sort.Slice(inbounds, func(i, j int) bool { return inbounds[i].Name < inbounds[j].Name })

		var proxyIDs []int64
		if len(n.ProxyIDs) > 0 {
			proxyIDs = make([]int64, len(n.ProxyIDs))
			copy(proxyIDs, n.ProxyIDs)
		}

		items = append(items, oas.NodesGetOKNodesItem{
			ID: n.ID, Name: n.Name, VpnHost: n.VPNHost,
			PanelBaseURL: n.PanelBaseURL, PanelBasePath: n.PanelBasePath, ProxyIds: proxyIDs, Inbounds: inbounds,
		})
	}

	return &oas.NodesGetOK{Nodes: items}, nil
}
