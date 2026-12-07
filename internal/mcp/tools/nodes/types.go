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
	Key   string `json:"key"`
	Type  string `json:"type,omitempty"`
	Value string `json:"value"`
}

// VlessSettings mirrors entity.VLESSSettings in snake_case for MCP tools.
type VlessSettings struct {
	Network     string   `json:"network"`
	Security    string   `json:"security"`
	Flow        string   `json:"flow,omitempty"`
	PublicKey   string   `json:"public_key,omitempty"`
	ShortID     string   `json:"short_id,omitempty"`
	ServerName  string   `json:"server_name,omitempty"`
	Fingerprint string   `json:"fingerprint,omitempty"`
	SNI         string   `json:"sni,omitempty"`
	ALPN        []string `json:"alpn,omitempty"`
	WSPath      string   `json:"ws_path,omitempty"`
	WSHost      string   `json:"ws_host,omitempty"`
	GRPCService string   `json:"grpc_service,omitempty"`
	XHTTPPath   string   `json:"xhttp_path,omitempty"`
	XHTTPHost   string   `json:"xhttp_host,omitempty"`
	XHTTPMode   string   `json:"xhttp_mode,omitempty"`
}

// Hysteria2Settings carries client-facing Hysteria2 parameters (rendered into YAML).
type Hysteria2Settings struct {
	Password     string `json:"password"`
	Obfs         string `json:"obfs,omitempty"`
	ObfsPassword string `json:"obfs_password,omitempty"`
	SNI          string `json:"sni,omitempty"`
	Up           string `json:"up,omitempty"`
	Down         string `json:"down,omitempty"`
}

// InboundOut is the public representation of one node inbound.
type InboundOut struct {
	ID        int64              `json:"id"`
	Name      string             `json:"name"`
	Port      int                `json:"port"`
	Kind      string             `json:"kind"`
	UDP       bool               `json:"udp"`
	VLESS     *VlessSettings     `json:"vless,omitempty"`
	Hysteria2 *Hysteria2Settings `json:"hysteria2,omitempty"`
	Options   []ProxyOption      `json:"options,omitempty"`
	UserCount *int               `json:"user_count,omitempty"`
}

// NodeOut represents a fleet node without exposing its write-only 3x-ui Bearer token.
type NodeOut struct {
	ID            int64        `json:"id"`
	Name          string       `json:"name"`
	VPNHost       string       `json:"vpn_host"`
	PanelBaseURL  string       `json:"panel_base_url"`
	PanelBasePath string       `json:"panel_base_path"`
	Inbounds      []InboundOut `json:"inbounds"`
}

func nodeToOut(n entity.Node, userCounts map[int64]int) NodeOut {
	inbounds := make([]InboundOut, 0, len(n.Inbounds))
	for _, in := range n.Inbounds {
		item := InboundOut{
			ID:        in.ID,
			Name:      in.Name,
			Port:      in.Port,
			Kind:      in.Kind,
			UDP:       in.UDP == nil || *in.UDP,
			VLESS:     vlessToOut(in.VLESS),
			Hysteria2: hysteria2ToOut(in.Hysteria2),
			Options:   optionsToOut(in.Options),
		}

		if userCounts != nil {
			cnt := userCounts[in.ID]
			item.UserCount = &cnt
		}

		inbounds = append(inbounds, item)
	}

	sort.Slice(inbounds, func(i, j int) bool { return inbounds[i].Name < inbounds[j].Name })

	return NodeOut{
		ID:            n.ID,
		Name:          n.Name,
		VPNHost:       n.VPNHost,
		PanelBaseURL:  n.PanelBaseURL,
		PanelBasePath: n.PanelBasePath,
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
		return mcpserver.NotFoundError("node not found")
	case errors.Is(err, entity.ErrNodeNameTaken):
		return mcpserver.ConflictError("a node with this name already exists")
	case errors.Is(err, entity.ErrInboundDuplicate):
		return mcpserver.ConflictError("inbound name is already used in the fleet")
	case errors.Is(err, entity.ErrInboundReferenced):
		return mcpserver.ReferencedError("inbound is still referenced by users or mihomo rules; detach them first")
	case errors.Is(err, entity.ErrValidationNodeName),
		errors.Is(err, entity.ErrValidationHost),
		errors.Is(err, entity.ErrValidationPanelURL),
		errors.Is(err, entity.ErrValidationBasePath),
		errors.Is(err, entity.ErrValidationPanelTokenRequired),
		errors.Is(err, entity.ErrValidationNoInbounds),
		errors.Is(err, entity.ErrValidationInboundName),
		errors.Is(err, entity.ErrValidationInboundPort),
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
