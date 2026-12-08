// Package node_save implements the nodeSave operation (POST /admin/api/nodes/save) —
// create (id 0/absent) or update a node and its inbounds. Validation and persistence live
// in the nodes service; this handler maps its errors to responses.
package node_save

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/oas"
)

// User-facing messages: name/inbound clashes (409), the field-validation sentinels the
// nodes service returns (400), and the FK refusal when an update drops a still-referenced
// inbound (400). Exported so apitest can assert against them without duplicating the text.
const (
	MsgPanelVersionCheck = "Could not read the 3x-ui version. Check the panel URL, base path and API token."
	MsgNodeNameTaken     = "A node with this name already exists"
	MsgInboundDuplicate  = "Inbound name already used in the fleet"

	MsgNodeName           = "Node name: allowed characters are a-z, 0-9, -, space and country flags"
	MsgHost               = "VPN host address is invalid — expected a host or IP (no scheme or port)"
	MsgPanelURL           = "3x-ui base URL is invalid — expected https://host:port (no path)"
	MsgBasePath           = "Enter a valid panel base path (e.g. /secret/)"
	MsgPanelTokenRequired = "Changing the 3x-ui panel URL or base path requires entering the API token again"
	MsgNoInbounds         = "Add at least one inbound"
	MsgInboundName        = "Inbound name: allowed characters are a-z, 0-9, -, space and country flags"
	MsgInboundPort        = "Inbound port must be a number between 1 and 65535"
	MsgPublicPort         = "Public port must be a number between 1 and 65535"
	MsgInboundNameUq      = "Duplicate inbound name"
	MsgInboundReferenced  = "Inbound is in use — first detach users and rules from it"

	MsgInboundKind     = "Inbound kind must be vless or hysteria2"
	MsgInboundSettings = "Hysteria2 settings are missing, or set on a non-hysteria2 inbound"
	MsgInboundOptions  = "Invalid custom options: check key format, reserved keys, duplicates, and value types"
	MsgHysteria2Pass   = "Hysteria2 inbound requires a password"                                //nolint:gosec // G101: user-facing validation message, not a credential
	MsgHysteria2Obfs   = `Hysteria2 obfs must be "salamander" and paired with an obfs password` //nolint:gosec // G101: user-facing validation message, not a credential
	MsgHysteria2Band   = `Hysteria2 up/down must be a bandwidth, e.g. "50 Mbps"`
	MsgHysteria2SNI    = "Hysteria2 SNI must be a valid host (no scheme or port)"
)

// Handler creates or updates a node from the node form.
type Handler struct {
	svc nodesService
}

// New builds the handler.
func New(svc nodesService) *Handler { return &Handler{svc: svc} }

// NodeSave implements oas.Handler: a name/inbound clash is a 409, invalid input or a
// still-referenced dropped inbound is a 400, any unexpected (store) failure is a 500.
func (h *Handler) NodeSave(ctx context.Context, req *oas.NodeSaveReq) (oas.NodeSaveRes, error) {
	n := entity.Node{
		ID:            req.ID.Or(0),
		Name:          strings.TrimSpace(req.Name),
		VPNHost:       strings.TrimSpace(req.VpnHost),
		PanelBaseURL:  strings.TrimSpace(req.PanelBaseURL),
		PanelBasePath: strings.TrimSpace(req.PanelBasePath),
		Token:         strings.TrimSpace(req.Token.Or("")),
		ProxyIDs:      req.ProxyIds,
	}

	for _, in := range req.Inbounds {
		if in.Port == 0 {
			continue // blank inbound row
		}

		// Kind is always explicit: default to vless, override with the request's kind.
		ib := entity.Inbound{ID: in.ID.Or(0), Name: strings.TrimSpace(in.Name), Port: in.Port, PublicPort: in.PublicPort.Or(0), Kind: entity.InboundKindVLESS}

		if k, ok := in.Kind.Get(); ok && string(k) != "" {
			ib.Kind = string(k)
		}

		if udp, ok := in.UDP.Get(); ok {
			ib.UDP = &udp
		}

		if ib.IsHysteria2() && ib.UDP == nil {
			udp := true
			ib.UDP = &udp
		}

		ib.ImportVLESS = in.ImportVless.Or(false)
		if v, ok := in.Vless.Get(); ok {
			ib.VLESS = &entity.VLESSSettings{Flow: v.Flow.Or(""), StreamInfo: entity.StreamInfo{
				Network: v.Network, Security: v.Security,
				PublicKey: v.PublicKey.Or(""), ShortID: v.ShortId.Or(""),
				ServerName: v.ServerName.Or(""), Fingerprint: v.Fingerprint.Or(""), SNI: v.Sni.Or(""), ALPN: v.Alpn,
				WSPath: v.WsPath.Or(""), WSHost: v.WsHost.Or(""), GRPCService: v.GrpcService.Or(""),
				XHTTP: entity.XHTTPSettings{
					Path: v.XhttpPath.Or(""),
					Host: v.XhttpHost.Or(""),
					Mode: v.XhttpMode.Or(""),
				},
			}}
		}

		if in.Options != nil {
			ib.Options = make([]entity.ProxyOption, 0, len(in.Options))
			for _, o := range in.Options {
				k := strings.TrimSpace(o.Key)

				v := strings.TrimSpace(o.Value)
				if k == "" && v == "" {
					continue
				}

				t := entity.ProxyOptionString
				if ot, ok := o.Type.Get(); ok && string(ot) != "" {
					t = entity.ProxyOptionType(ot)
				}

				ib.Options = append(ib.Options, entity.ProxyOption{Key: k, Type: t, Value: v})
			}
		}

		if ib.Kind == entity.InboundKindHysteria2 {
			h, _ := in.Hysteria2.Get() // zero value when absent → an empty-cred hysteria2 inbound
			ib.Hysteria2 = &entity.Hysteria2Settings{
				Password:     strings.TrimSpace(h.Password.Or("")),
				Obfs:         strings.TrimSpace(h.Obfs.Or("")),
				ObfsPassword: strings.TrimSpace(h.ObfsPassword.Or("")),
				SNI:          strings.TrimSpace(h.Sni.Or("")),
				Up:           strings.TrimSpace(h.Up.Or("")),
				Down:         strings.TrimSpace(h.Down.Or("")),
			}
		}

		n.Inbounds = append(n.Inbounds, ib)
	}

	if _, err := h.svc.Save(ctx, n); err != nil {
		return h.mapErr(n.Name, err)
	}

	return &oas.MessageResponse{Message: "Node saved: " + n.Name}, nil
}

// mapErr classifies a Save failure: name/inbound clash → 409; validation / still-referenced
// inbound → 400 with a per-rule message; anything else (store) → 500.
func (h *Handler) mapErr(name string, err error) (oas.NodeSaveRes, error) {
	bad := func(msg string) (oas.NodeSaveRes, error) {
		slog.Warn("handler node_save: rejected", "name", name)
		return &oas.NodeSaveBadRequest{ErrMessage: msg}, nil
	}

	var versionErr *entity.PanelVersionError
	switch {
	case errors.As(err, &versionErr):
		reported := versionErr.Reported
		if reported == "" {
			reported = "not reported"
		}

		return bad(fmt.Sprintf("Unsupported 3x-ui version (%s). A stable release of %s or later is required.", reported, versionErr.Minimum))
	case errors.Is(err, entity.ErrPanelVersionCheck):
		return &oas.NodeSaveBadGateway{ErrMessage: MsgPanelVersionCheck}, nil
	case errors.Is(err, entity.ErrVLESSImport):
		slog.Warn("handler node_save: panel import failed", "node", name, "err", err)
		return &oas.NodeSaveBadGateway{ErrMessage: "Could not read VLESS settings from the panel. Check the URL and API token, or enter settings manually."}, nil
	case errors.Is(err, entity.ErrVLESSInbound):
		return bad("No VLESS inbound on the panel matches the requested port.")
	case errors.Is(err, entity.ErrVLESSFlow):
		return bad("Panel clients use different flows. Choose a flow manually for new clients.")
	case errors.Is(err, entity.ErrVLESSSettings):
		return bad("Invalid VLESS settings. Check the transport, security and flow. REALITY requires a public key and server name.")
	case errors.Is(err, entity.ErrNodeNameTaken):
		slog.Warn("handler node_save: node name taken", "name", name)
		return &oas.NodeSaveConflict{ErrMessage: MsgNodeNameTaken}, nil
	case errors.Is(err, entity.ErrInboundDuplicate):
		slog.Warn("handler node_save: inbound duplicate", "name", name)
		return &oas.NodeSaveConflict{ErrMessage: MsgInboundDuplicate}, nil
	case errors.Is(err, entity.ErrInboundReferenced):
		slog.Warn("handler node_save: inbound still referenced", "name", name)
		return &oas.NodeSaveBadRequest{ErrMessage: MsgInboundReferenced}, nil
	case errors.Is(err, entity.ErrProxyNotFound):
		return bad("One or more selected outbound proxies no longer exist.")
	case errors.Is(err, entity.ErrValidationNodeName):
		return bad(MsgNodeName)
	case errors.Is(err, entity.ErrValidationHost):
		return bad(MsgHost)
	case errors.Is(err, entity.ErrValidationPanelURL):
		return bad(MsgPanelURL)
	case errors.Is(err, entity.ErrValidationBasePath):
		return bad(MsgBasePath)
	case errors.Is(err, entity.ErrValidationPanelTokenRequired):
		return bad(MsgPanelTokenRequired)
	case errors.Is(err, entity.ErrValidationNoInbounds):
		return bad(MsgNoInbounds)
	case errors.Is(err, entity.ErrValidationInboundName):
		return bad(MsgInboundName)
	case errors.Is(err, entity.ErrValidationInboundPort):
		return bad(MsgInboundPort)
	case errors.Is(err, entity.ErrValidationPublicPort):
		return bad(MsgPublicPort)
	case errors.Is(err, entity.ErrValidationInboundNameUq):
		return bad(MsgInboundNameUq)
	case errors.Is(err, entity.ErrValidationHysteria2UDP):
		return bad("Hysteria2 requires UDP support.")
	case errors.Is(err, entity.ErrValidationHysteria2Pass):
		return bad(MsgHysteria2Pass)
	case errors.Is(err, entity.ErrValidationInboundKind):
		return bad(MsgInboundKind)
	case errors.Is(err, entity.ErrValidationInboundSettings):
		return bad(MsgInboundSettings)
	case errors.Is(err, entity.ErrValidationInboundOptions):
		return bad(MsgInboundOptions)
	case errors.Is(err, entity.ErrValidationHysteria2Obfs):
		return bad(MsgHysteria2Obfs)
	case errors.Is(err, entity.ErrValidationHysteria2Band):
		return bad(MsgHysteria2Band)
	case errors.Is(err, entity.ErrValidationHysteria2SNI):
		return bad(MsgHysteria2SNI)
	default:
		slog.Error("handler node_save: save failed", "name", name, "err", err)
		return nil, err
	}
}
