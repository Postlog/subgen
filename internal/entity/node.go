package entity

// Node is a fleet node: a VPN host + its 3x-ui panel + the inbounds it exposes.
type Node struct {
	ID   int64
	Name string // display/wire name; allows ASCII letters/digits/-/space + country flags (e.g. "🇷🇺 RU1")
	// VPNHost is what clients dial (server= in the proxy).
	VPNHost string
	// PanelBaseURL/PanelBasePath stay strings (not *url.URL): they round-trip
	// through SQLite text and HTML forms and are only joined with the API path —
	// net/url.URL (a mutable struct, verbose to (un)marshal) buys nothing here.
	// Format is validated at the handler boundary (web.ValidateNode).
	PanelBaseURL  string
	PanelBasePath string
	Token         string   // 3x-ui API Bearer token (write-only in the UI)
	ProxyIDs      []int64  // assigned outbound proxy IDs (nil on save = preserve existing bindings)
	ProxyURLs     []string // resolved enabled outbound proxy URLs for panel calls
	Inbounds      []Inbound
}

// PanelTarget builds the 3x-ui panel connection target for this node, including any
// resolved outbound proxy URLs.
func (n Node) PanelTarget() PanelTarget {
	return PanelTarget{
		BaseURL:   n.PanelBaseURL,
		BasePath:  n.PanelBasePath,
		Token:     n.Token,
		ProxyURLs: n.ProxyURLs,
	}
}

// Inbound kinds. Both are full inbounds — access is granted the same way (user_connections,
// decided in the admin). They differ only in where the proxy PARAMS come from: VLESS (the
// default, and every pre-0005 inbound) is panel-managed — the port bridges to a real 3x-ui
// inbound and clients are provisioned there; Hysteria2 has no 3x-ui inbound (Xray-core has
// no hysteria2), so subgen renders it from the stored Hysteria2 creds and skips panel
// provisioning for it.
const (
	InboundKindVLESS     = "vless"
	InboundKindHysteria2 = "hysteria2"
)

// Inbound is one inbound on a node: a fleet-wide unique name and a per-node unique port. Kind selects how it's
// treated. For the default VLESS kind the port bridges to the external 3x-ui inbound
// (opaque to subgen otherwise). For the Hysteria2 kind the port is the daemon's UDP listen
// port and Hysteria2 carries the client creds (identity is server-side, by daemon port →
// Xray inbound tag — see docs/hysteria2.md); it is never provisioned on a panel.
type Inbound struct {
	ID         int64  // node_inbounds.id (0 until persisted); referenced by user_connections
	Name       string // ASCII letters/digits/-/space and country flags, unique across the fleet (e.g. "force")
	Port       int    // 3x-ui panel inbound port (used to match the panel inbound on VLESS)
	PublicPort int    // optional client-facing port override for subscriptions (0 = use Port)
	Kind       string // InboundKindVLESS | InboundKindHysteria2 — always explicit (never empty)

	UDP         *bool // Omitted on older requests: keep existing value, default enabled on create.
	VLESS       *VLESSSettings
	ImportVLESS bool // explicit refresh on an existing inbound
	Hysteria2   *Hysteria2Settings
	// Options holds arbitrary Mihomo proxy options (dot-path keys) merged on top of the
	// protocol core fields. A nil slice on an existing VLESS keep-edit means "omitted by
	// caller, preserve stored options"; a non-nil empty slice explicitly clears options.
	Options []ProxyOption
}

// ProxyOptionType selects how a ProxyOption value is rendered into Mihomo YAML.
type ProxyOptionType string

const (
	ProxyOptionString ProxyOptionType = "string"
	ProxyOptionInt    ProxyOptionType = "int"
	ProxyOptionBool   ProxyOptionType = "bool"
)

// ProxyOption is one extra Mihomo proxy field keyed by dot-path (e.g. "packet-encoding"
// or "xhttp-opts.reuse-settings.h-keep-alive-period").
type ProxyOption struct {
	Key   string
	Type  ProxyOptionType
	Value string
}

// VLESSSettings contains only public connection parameters shared by an inbound.
type VLESSSettings struct {
	StreamInfo
	Flow string
}

// VLESSImportRequest carries the target panel coordinates and current form options for
// live importing a single VLESS inbound in the node editor.
type VLESSImportRequest struct {
	NodeID        int64
	PanelBaseURL  string
	PanelBasePath string
	Token         string
	ProxyIDs      []int64 // nil = fall back to existing node bindings when NodeID > 0
	Port          int
	Options       []ProxyOption
}

// Hysteria2Settings are the stored creds for a hysteria2 inbound (rendered from here, since
// there's no 3x-ui inbound to read them from). Server = the node's VPNHost, port =
// Inbound.Port; SNI defaults to VPNHost when empty. Password is the plain hysteria2 password
// (Design A server uses type:password; no UUID). See docs/hysteria2.md. No serialization
// tags — the DB blob is (un)marshalled through a repo-local DTO at the persistence boundary.
type Hysteria2Settings struct {
	Password     string
	Obfs         string // e.g. "salamander"
	ObfsPassword string
	SNI          string
	Up           string // Brutal hint, e.g. "50 Mbps"
	Down         string
}

// IsHysteria2 reports whether this inbound is a hysteria2 node.
func (in Inbound) IsHysteria2() bool { return in.Kind == InboundKindHysteria2 }

// ClientPort returns the port clients should dial in rendered subscriptions: PublicPort
// when set, otherwise Port.
func (in Inbound) ClientPort() int {
	if in.PublicPort > 0 {
		return in.PublicPort
	}

	return in.Port
}
