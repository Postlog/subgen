// Package proxies_get implements the proxiesGet operation (GET /admin/api/proxies) —
// returns configured outbound proxies plus selectable 3x-ui panels and mirrored external
// rule-providers for the admin Proxy dialog.
package proxies_get

import (
	"context"
	"log/slog"

	"github.com/postlog/subgen/internal/netproxy"
	"github.com/postlog/subgen/internal/oas"
)

// Handler serves outbound proxies and target catalogs.
type Handler struct {
	proxies proxiesService
	nodes   nodesRepo
}

// New builds the handler.
func New(proxies proxiesService, nodes nodesRepo) *Handler {
	return &Handler{proxies: proxies, nodes: nodes}
}

// ProxiesGet implements oas.Handler.
func (h *Handler) ProxiesGet(ctx context.Context) (oas.ProxiesGetRes, error) {
	list, err := h.proxies.List(ctx)
	if err != nil {
		slog.Error("handler proxies_get: list proxies failed", "err", err)
		return nil, err
	}

	nodes, err := h.nodes.List(ctx)
	if err != nil {
		slog.Error("handler proxies_get: list nodes failed", "err", err)
		return nil, err
	}

	mirrored, err := h.proxies.ListMirroredProviders(ctx)
	if err != nil {
		slog.Error("handler proxies_get: list mirrored providers failed", "err", err)
		return nil, err
	}

	outProxies := make([]oas.ProxiesGetOKProxiesItem, 0, len(list))
	for _, p := range list {
		nodeIDs := make([]int64, len(p.NodeIDs))
		copy(nodeIDs, p.NodeIDs)

		rps := make([]oas.ProxiesGetOKProxiesItemRuleProvidersItem, 0, len(p.RuleProviders))
		for _, rp := range p.RuleProviders {
			rps = append(rps, oas.ProxiesGetOKProxiesItemRuleProvidersItem{
				ConfigId: rp.ConfigID,
				Name:     rp.Name,
			})
		}

		baseURL, username, password := netproxy.SplitURL(p.URL)

		item := oas.ProxiesGetOKProxiesItem{
			ID:            p.ID,
			Name:          p.Name,
			URL:           baseURL,
			RedactedUrl:   netproxy.RedactURL(p.URL),
			Enabled:       p.Enabled,
			NodeIds:       nodeIDs,
			RuleProviders: rps,
		}
		if username != "" {
			item.Username = oas.NewOptString(username)
		}

		if password != "" {
			item.Password = oas.NewOptString(password)
		}

		outProxies = append(outProxies, item)
	}

	outNodes := make([]oas.ProxiesGetOKNodesItem, 0, len(nodes))
	for _, n := range nodes {
		outNodes = append(outNodes, oas.ProxiesGetOKNodesItem{
			ID:           n.ID,
			Name:         n.Name,
			PanelBaseURL: n.PanelBaseURL,
		})
	}

	outMirrored := make([]oas.ProxiesGetOKMirroredProvidersItem, 0, len(mirrored))
	for _, m := range mirrored {
		outMirrored = append(outMirrored, oas.ProxiesGetOKMirroredProvidersItem{
			ConfigId:    m.ConfigID,
			ConfigLabel: m.ConfigLabel,
			Name:        m.Name,
			URL:         m.URL,
		})
	}

	return &oas.ProxiesGetOK{
		Proxies:           outProxies,
		Nodes:             outNodes,
		MirroredProviders: outMirrored,
	}, nil
}
