// Package node_import_vless implements the nodeImportVless operation
// (POST /admin/api/nodes/import-vless) — live-reads a VLESS inbound's core settings and
// panel-mapped options from 3x-ui so the node form can prefill them directly in the modal.
package node_import_vless

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/oas"
)

const (
	MsgPanelURL           = "3x-ui base URL is invalid — expected https://host:port (no path)"
	MsgBasePath           = "Enter a valid panel base path (e.g. /secret/)"
	MsgPanelTokenRequired = "Changing the 3x-ui panel URL or base path requires entering the API token again"
	MsgInboundPort        = "Inbound port must be a number between 1 and 65535"
	MsgVLESSImport        = "Could not read VLESS settings from the panel. Check the URL and API token."
	MsgVLESSInbound       = "No VLESS inbound on the panel matches the requested port."
	MsgVLESSFlow          = "Panel clients use different flows. Choose a flow manually for new clients."
	MsgVLESSSettings      = "Invalid VLESS settings returned by the panel."
)

// Handler imports VLESS inbound parameters from a 3x-ui panel.
type Handler struct {
	svc nodesService
}

// New builds the handler.
func New(svc nodesService) *Handler { return &Handler{svc: svc} }

// NodeImportVless implements oas.Handler.
func (h *Handler) NodeImportVless(ctx context.Context, req *oas.NodeImportVlessReq) (oas.NodeImportVlessRes, error) {
	opts := make([]entity.ProxyOption, 0, len(req.Options))
	for _, o := range req.Options {
		k := strings.TrimSpace(o.Key)

		v := strings.TrimSpace(o.Value)
		if k == "" && v == "" {
			continue
		}

		t := entity.ProxyOptionString
		if ot, ok := o.Type.Get(); ok && string(ot) != "" {
			t = entity.ProxyOptionType(ot)
		}

		opts = append(opts, entity.ProxyOption{Key: k, Type: t, Value: v})
	}

	vless, merged, err := h.svc.ImportVLESS(ctx, entity.VLESSImportRequest{
		NodeID:        req.NodeId.Or(0),
		PanelBaseURL:  strings.TrimSpace(req.PanelBaseURL),
		PanelBasePath: strings.TrimSpace(req.PanelBasePath),
		Token:         strings.TrimSpace(req.Token.Or("")),
		ProxyIDs:      req.ProxyIds,
		Port:          req.Port,
		Options:       opts,
	})
	if err != nil {
		return h.mapErr(req.Port, err)
	}

	outOpts := make([]oas.ProxyOption, len(merged))
	for i, o := range merged {
		t := oas.ProxyOptionType(o.Type)
		if t == "" {
			t = oas.ProxyOptionTypeString
		}

		outOpts[i] = oas.ProxyOption{Key: o.Key, Type: oas.NewOptProxyOptionType(t), Value: o.Value}
	}

	return &oas.NodeImportVlessOK{
		Vless: oas.VlessSettings{
			Network: vless.Network, Security: vless.Security, Flow: oas.NewOptString(vless.Flow),
			PublicKey: oas.NewOptString(vless.PublicKey), ShortId: oas.NewOptString(vless.ShortID),
			ServerName: oas.NewOptString(vless.ServerName), Fingerprint: oas.NewOptString(vless.Fingerprint),
			Sni: oas.NewOptString(vless.SNI), Alpn: vless.ALPN,
			WsPath: oas.NewOptString(vless.WSPath), WsHost: oas.NewOptString(vless.WSHost),
			GrpcService: oas.NewOptString(vless.GRPCService),
			XhttpPath:   oas.NewOptString(vless.XHTTP.Path), XhttpHost: oas.NewOptString(vless.XHTTP.Host),
			XhttpMode: oas.NewOptString(vless.XHTTP.Mode),
		},
		Options: outOpts,
	}, nil
}

func (h *Handler) mapErr(port int, err error) (oas.NodeImportVlessRes, error) {
	bad := func(msg string) (oas.NodeImportVlessRes, error) {
		slog.Warn("handler node_import_vless: rejected", "port", port)
		return &oas.NodeImportVlessBadRequest{ErrMessage: msg}, nil
	}

	switch {
	case errors.Is(err, entity.ErrValidationPanelURL):
		return bad(MsgPanelURL)
	case errors.Is(err, entity.ErrValidationBasePath):
		return bad(MsgBasePath)
	case errors.Is(err, entity.ErrValidationPanelTokenRequired):
		return bad(MsgPanelTokenRequired)
	case errors.Is(err, entity.ErrValidationInboundPort):
		return bad(MsgInboundPort)
	case errors.Is(err, entity.ErrVLESSImport):
		slog.Warn("handler node_import_vless: panel import failed", "port", port, "err", err)
		return &oas.NodeImportVlessBadGateway{ErrMessage: MsgVLESSImport}, nil
	case errors.Is(err, entity.ErrVLESSInbound):
		return bad(MsgVLESSInbound)
	case errors.Is(err, entity.ErrVLESSFlow):
		return bad(MsgVLESSFlow)
	case errors.Is(err, entity.ErrVLESSSettings):
		return bad(MsgVLESSSettings)
	default:
		slog.Error("handler node_import_vless: import failed", "port", port, "err", err)
		return nil, err
	}
}
