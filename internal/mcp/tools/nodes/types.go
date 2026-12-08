package nodes

import (
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/postlog/subgen/internal/entity"
	mcpserver "github.com/postlog/subgen/internal/mcp/server"
)

// ProxyOption is one dot-path Mihomo proxy option merged on top of protocol core fields.
type ProxyOption struct {
	Key   string `json:"key" jsonschema:"Dot-path Mihomo proxy field key (e.g. packet-encoding, smux.enabled). Protocol core keys are reserved."`
	Type  string `json:"type,omitempty" jsonschema:"Value rendering type in YAML: string (default), int, or bool."`
	Value string `json:"value" jsonschema:"String-encoded option value matching the declared type."`
}

// VlessSettings mirrors entity.VLESSSettings in snake_case for MCP tools.
type VlessSettings struct {
	Network     string   `json:"network" jsonschema:"VLESS transport network (tcp, ws, grpc, or xhttp)."`
	Security    string   `json:"security" jsonschema:"VLESS transport security (none, tls, or reality)."`
	Flow        string   `json:"flow,omitempty" jsonschema:"VLESS flow (e.g. xtls-rprx-vision)."`
	PublicKey   string   `json:"public_key,omitempty" jsonschema:"REALITY public key (required when security=reality)."`
	ShortID     string   `json:"short_id,omitempty" jsonschema:"REALITY short ID hex string."`
	ServerName  string   `json:"server_name,omitempty" jsonschema:"REALITY serverName (SNI) spoofed during handshake."`
	Fingerprint string   `json:"fingerprint,omitempty" jsonschema:"uTLS client fingerprint (e.g. chrome, firefox, randomized)."`
	SNI         string   `json:"sni,omitempty" jsonschema:"TLS SNI hostname when security=tls (defaults to vpn_host if omitted)."`
	ALPN        []string `json:"alpn,omitempty" jsonschema:"TLS ALPN protocol list (e.g. [h2, http/1.1])."`
	WSPath      string   `json:"ws_path,omitempty" jsonschema:"WebSocket request path when network=ws."`
	WSHost      string   `json:"ws_host,omitempty" jsonschema:"WebSocket Host header when network=ws."`
	GRPCService string   `json:"grpc_service,omitempty" jsonschema:"gRPC serviceName when network=grpc."`
	XHTTPPath   string   `json:"xhttp_path,omitempty" jsonschema:"XHTTP request path when network=xhttp."`
	XHTTPHost   string   `json:"xhttp_host,omitempty" jsonschema:"XHTTP Host header when network=xhttp."`
	XHTTPMode   string   `json:"xhttp_mode,omitempty" jsonschema:"XHTTP mode when network=xhttp (e.g. auto, packet-up, stream-up)."`
}

// Hysteria2Settings carries client-facing Hysteria2 parameters (rendered into YAML).
type Hysteria2Settings struct {
	Password     string `json:"password" jsonschema:"Client-facing Hysteria2 authentication password rendered into subscription YAML."`
	Obfs         string `json:"obfs,omitempty" jsonschema:"Optional Hysteria2 obfuscator (only salamander is supported). Must be paired with obfs_password."`
	ObfsPassword string `json:"obfs_password,omitempty" jsonschema:"Salamander obfuscation password (required when obfs=salamander)."`
	SNI          string `json:"sni,omitempty" jsonschema:"Optional TLS SNI hostname for Hysteria2."`
	Up           string `json:"up,omitempty" jsonschema:"Optional client upload bandwidth hint (e.g. 50 Mbps)."`
	Down         string `json:"down,omitempty" jsonschema:"Optional client download bandwidth hint (e.g. 100 Mbps)."`
}

// InboundOut is the public representation of one node inbound.
type InboundOut struct {
	ID         int64              `json:"id"`
	Name       string             `json:"name"`
	Port       int                `json:"port"`
	PublicPort int                `json:"public_port,omitempty"`
	Kind       string             `json:"kind"`
	UDP        bool               `json:"udp"`
	VLESS      *VlessSettings     `json:"vless,omitempty"`
	Hysteria2  *Hysteria2Settings `json:"hysteria2,omitempty"`
	Options    []ProxyOption      `json:"options,omitempty"`
	UserCount  *int               `json:"user_count,omitempty"`
}

// NodeOut represents a fleet node without exposing its write-only 3x-ui Bearer token.
type NodeOut struct {
	ID            int64        `json:"id"`
	Name          string       `json:"name"`
	VPNHost       string       `json:"vpn_host"`
	PanelBaseURL  string       `json:"panel_base_url"`
	PanelBasePath string       `json:"panel_base_path"`
	ProxyIDs      []int64      `json:"proxy_ids,omitempty"`
	Inbounds      []InboundOut `json:"inbounds"`
}

func nodeToOut(n entity.Node, userCounts map[int64]int) NodeOut {
	inbounds := make([]InboundOut, 0, len(n.Inbounds))
	for _, in := range n.Inbounds {
		item := InboundOut{
			ID:         in.ID,
			Name:       in.Name,
			Port:       in.Port,
			PublicPort: in.PublicPort,
			Kind:       in.Kind,
			UDP:        in.UDP == nil || *in.UDP,
			VLESS:      vlessToOut(in.VLESS),
			Hysteria2:  hysteria2ToOut(in.Hysteria2),
			Options:    optionsToOut(in.Options),
		}

		if userCounts != nil {
			cnt := userCounts[in.ID]
			item.UserCount = &cnt
		}

		inbounds = append(inbounds, item)
	}

	sort.Slice(inbounds, func(i, j int) bool { return inbounds[i].Name < inbounds[j].Name })

	var proxyIDs []int64
	if len(n.ProxyIDs) > 0 {
		proxyIDs = make([]int64, len(n.ProxyIDs))
		copy(proxyIDs, n.ProxyIDs)
	}

	return NodeOut{
		ID:            n.ID,
		Name:          n.Name,
		VPNHost:       n.VPNHost,
		PanelBaseURL:  n.PanelBaseURL,
		PanelBasePath: n.PanelBasePath,
		ProxyIDs:      proxyIDs,
		Inbounds:      inbounds,
	}
}

func vlessToOut(v *entity.VLESSSettings) *VlessSettings {
	if v == nil {
		return nil
	}

	return &VlessSettings{
		Network:     v.Network,
		Security:    v.Security,
		Flow:        v.Flow,
		PublicKey:   v.PublicKey,
		ShortID:     v.ShortID,
		ServerName:  v.ServerName,
		Fingerprint: v.Fingerprint,
		SNI:         v.SNI,
		ALPN:        v.ALPN,
		WSPath:      v.WSPath,
		WSHost:      v.WSHost,
		GRPCService: v.GRPCService,
		XHTTPPath:   v.XHTTP.Path,
		XHTTPHost:   v.XHTTP.Host,
		XHTTPMode:   v.XHTTP.Mode,
	}
}

func vlessFromIn(v *VlessSettings) *entity.VLESSSettings {
	if v == nil {
		return nil
	}

	return &entity.VLESSSettings{
		Flow: strings.TrimSpace(v.Flow),
		StreamInfo: entity.StreamInfo{
			Network:     strings.TrimSpace(v.Network),
			Security:    strings.TrimSpace(v.Security),
			PublicKey:   strings.TrimSpace(v.PublicKey),
			ShortID:     strings.TrimSpace(v.ShortID),
			ServerName:  strings.TrimSpace(v.ServerName),
			Fingerprint: strings.TrimSpace(v.Fingerprint),
			SNI:         strings.TrimSpace(v.SNI),
			ALPN:        v.ALPN,
			WSPath:      strings.TrimSpace(v.WSPath),
			WSHost:      strings.TrimSpace(v.WSHost),
			GRPCService: strings.TrimSpace(v.GRPCService),
			XHTTP: entity.XHTTPSettings{
				Path: strings.TrimSpace(v.XHTTPPath),
				Host: strings.TrimSpace(v.XHTTPHost),
				Mode: strings.TrimSpace(v.XHTTPMode),
			},
		},
	}
}

func hysteria2ToOut(h *entity.Hysteria2Settings) *Hysteria2Settings {
	if h == nil {
		return nil
	}

	return &Hysteria2Settings{
		Password:     h.Password,
		Obfs:         h.Obfs,
		ObfsPassword: h.ObfsPassword,
		SNI:          h.SNI,
		Up:           h.Up,
		Down:         h.Down,
	}
}

func hysteria2FromIn(h *Hysteria2Settings) *entity.Hysteria2Settings {
	if h == nil {
		return nil
	}

	return &entity.Hysteria2Settings{
		Password:     strings.TrimSpace(h.Password),
		Obfs:         strings.TrimSpace(h.Obfs),
		ObfsPassword: strings.TrimSpace(h.ObfsPassword),
		SNI:          strings.TrimSpace(h.SNI),
		Up:           strings.TrimSpace(h.Up),
		Down:         strings.TrimSpace(h.Down),
	}
}

func optionsToOut(opts []entity.ProxyOption) []ProxyOption {
	if len(opts) == 0 {
		return nil
	}

	out := make([]ProxyOption, len(opts))
	for i, o := range opts {
		t := string(o.Type)
		if t == "" {
			t = string(entity.ProxyOptionString)
		}

		out[i] = ProxyOption{Key: o.Key, Type: t, Value: o.Value}
	}

	return out
}

func optionsFromIn(opts []ProxyOption) []entity.ProxyOption {
	if opts == nil {
		return nil
	}

	out := make([]entity.ProxyOption, 0, len(opts))
	for _, o := range opts {
		k := strings.TrimSpace(o.Key)

		v := strings.TrimSpace(o.Value)
		if k == "" && v == "" {
			continue
		}

		t := entity.ProxyOptionString
		if strings.TrimSpace(o.Type) != "" {
			t = entity.ProxyOptionType(strings.TrimSpace(o.Type))
		}

		out = append(out, entity.ProxyOption{Key: k, Type: t, Value: v})
	}

	return out
}

func mapNodeError(err error) error {
	var verErr *entity.PanelVersionError

	switch {
	case errors.As(err, &verErr):
		reported := verErr.Reported
		if reported == "" {
			reported = "not reported"
		}

		return mcpserver.PanelIncompatibleError(
			fmt.Sprintf("unsupported 3x-ui version (%s); minimum required is %s", reported, verErr.Minimum),
		)
	case errors.Is(err, entity.ErrPanelVersionCheck), errors.Is(err, entity.ErrVLESSImport):
		return mcpserver.PanelUnreachableError("could not reach 3x-ui panel or read VLESS settings; verify panel URL, base path, and API token")
	case errors.Is(err, entity.ErrNodeNotFound), errors.Is(err, sql.ErrNoRows):
		return mcpserver.NotFoundError("node not found; call subgen_list_nodes to discover valid node IDs and names")
	case errors.Is(err, entity.ErrProxyNotFound):
		return mcpserver.NotFoundError("one or more proxy_ids do not exist; call subgen_list_proxies to discover valid proxy IDs")
	case errors.Is(err, entity.ErrNodeNameTaken):
		return mcpserver.ConflictError("a node with this name already exists; call subgen_list_nodes to inspect existing nodes")
	case errors.Is(err, entity.ErrInboundDuplicate):
		return mcpserver.ConflictError("inbound name is already used in the fleet; choose a unique name")
	case errors.Is(err, entity.ErrInboundReferenced):
		return mcpserver.ReferencedError("inbound is still referenced by users or mihomo rules; detach them first via subgen_edit_user / subgen_patch_mihomo_config")
	case errors.Is(err, entity.ErrValidationNodeName),
		errors.Is(err, entity.ErrValidationHost),
		errors.Is(err, entity.ErrValidationPanelURL),
		errors.Is(err, entity.ErrValidationBasePath),
		errors.Is(err, entity.ErrValidationPanelTokenRequired),
		errors.Is(err, entity.ErrValidationNoInbounds),
		errors.Is(err, entity.ErrValidationInboundName),
		errors.Is(err, entity.ErrValidationInboundPort),
		errors.Is(err, entity.ErrValidationPublicPort),
		errors.Is(err, entity.ErrValidationInboundNameUq),
		errors.Is(err, entity.ErrValidationInboundKind),
		errors.Is(err, entity.ErrValidationInboundSettings),
		errors.Is(err, entity.ErrValidationInboundOptions),
		errors.Is(err, entity.ErrValidationHysteria2UDP),
		errors.Is(err, entity.ErrValidationHysteria2Pass),
		errors.Is(err, entity.ErrValidationHysteria2Obfs),
		errors.Is(err, entity.ErrValidationHysteria2Band),
		errors.Is(err, entity.ErrValidationHysteria2SNI),
		errors.Is(err, entity.ErrVLESSInbound),
		errors.Is(err, entity.ErrVLESSFlow),
		errors.Is(err, entity.ErrVLESSSettings):
		return mcpserver.ValidationError(err.Error(), nil)
	default:
		return err
	}
}
