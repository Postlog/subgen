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
			// Return the non-secret hysteria2 params so the edit form prefills them; the
			// password is write-only and deliberately never sent back.
			if v := in.VLESS; v != nil {
				item.Vless = oas.NewOptVlessSettings(oas.VlessSettings{
					Network: v.Network, Security: v.Security, Flow: oas.NewOptString(v.Flow),
					PacketEncoding: oas.NewOptString(v.PacketEncoding),
					PublicKey:      oas.NewOptString(v.PublicKey),
					ShortId:        oas.NewOptString(v.ShortID), ServerName: oas.NewOptString(v.ServerName),
					Fingerprint: oas.NewOptString(v.Fingerprint), Sni: oas.NewOptString(v.SNI), Alpn: v.ALPN,
					WsPath: oas.NewOptString(v.WSPath), WsHost: oas.NewOptString(v.WSHost), GrpcService: oas.NewOptString(v.GRPCService),
					XhttpPath: oas.NewOptString(v.XHTTP.Path), XhttpHost: oas.NewOptString(v.XHTTP.Host), XhttpMode: oas.NewOptString(v.XHTTP.Mode),
					XhttpPaddingBytes:     oas.NewOptString(v.XHTTP.XPaddingBytes),
					XhttpMaxConcurrency:   oas.NewOptString(v.XHTTP.Reuse.MaxConcurrency),
					XhttpMaxConnections:   oas.NewOptString(v.XHTTP.Reuse.MaxConnections),
					XhttpCMaxReuseTimes:   oas.NewOptString(v.XHTTP.Reuse.CMaxReuseTimes),
					XhttpHMaxRequestTimes: oas.NewOptString(v.XHTTP.Reuse.HMaxRequestTimes),
					XhttpHMaxReusableSecs: oas.NewOptString(v.XHTTP.Reuse.HMaxReusableSecs),
					XhttpHKeepAlivePeriod: oas.NewOptString(v.XHTTP.Reuse.HKeepAlivePeriod),
				})
			}

			if in.Hysteria2 != nil {
				item.Hysteria2 = oas.NewOptNodesGetOKNodesItemInboundsItemHysteria2(oas.NodesGetOKNodesItemInboundsItemHysteria2{
					Obfs: oas.NewOptString(in.Hysteria2.Obfs),
					Sni:  oas.NewOptString(in.Hysteria2.SNI),
					Up:   oas.NewOptString(in.Hysteria2.Up),
					Down: oas.NewOptString(in.Hysteria2.Down),
				})
			}

			inbounds = append(inbounds, item)
		}
		// Deterministic order by name.
		sort.Slice(inbounds, func(i, j int) bool { return inbounds[i].Name < inbounds[j].Name })

		items = append(items, oas.NodesGetOKNodesItem{
			ID: n.ID, Name: n.Name, VpnHost: n.VPNHost,
			PanelBaseURL: n.PanelBaseURL, PanelBasePath: n.PanelBasePath, Inbounds: inbounds,
		})
	}

	return &oas.NodesGetOK{Nodes: items}, nil
}
