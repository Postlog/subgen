package nodes

import (
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/mihomo"
)

// validateNode checks a node and its inbounds, normalising the base path (mutates n) and
// returning an entity.ErrValidation* sentinel on the first problem. A node may expose any
// number of inbounds; inbound names must be unique, while ports may be shared (e.g. TCP VLESS
// and UDP Hysteria2 both on 443). Node and inbound names allow spaces and country flags so
// migrated proxy labels can be edited.
func validateNode(n *entity.Node) error {
	n.Name = strings.TrimSpace(n.Name)
	if !isRegistryName(n.Name) {
		return entity.ErrValidationNodeName
	}

	if !isHostOrIP(n.VPNHost) {
		return entity.ErrValidationHost
	}

	if !validPanelURL(n.PanelBaseURL) {
		return entity.ErrValidationPanelURL
	}

	if n.PanelBasePath == "" {
		return entity.ErrValidationBasePath
	}

	if !strings.HasPrefix(n.PanelBasePath, "/") {
		n.PanelBasePath = "/" + n.PanelBasePath
	}

	if !validPanelBasePath(n.PanelBasePath) {
		return entity.ErrValidationBasePath
	}

	if len(n.Inbounds) == 0 {
		return entity.ErrValidationNoInbounds
	}

	seenName := map[string]bool{}

	for i := range n.Inbounds {
		n.Inbounds[i].Name = strings.TrimSpace(n.Inbounds[i].Name)
		in := n.Inbounds[i]

		switch {
		case !isRegistryName(in.Name) || mihomo.IsReservedPolicyName(in.Name):
			return entity.ErrValidationInboundName
		case in.Port < 1 || in.Port > 65535:
			return entity.ErrValidationInboundPort
		case in.PublicPort < 0 || in.PublicPort > 65535:
			return entity.ErrValidationPublicPort
		case seenName[in.Name]:
			return entity.ErrValidationInboundNameUq
		}

		if err := validateInboundKind(in, n.ID > 0 && in.ID > 0); err != nil {
			return err
		}

		if err := validateInboundOptions(in.Options); err != nil {
			return err
		}

		seenName[in.Name] = true
	}

	return nil
}

// validateInboundKind checks an inbound's kind and its kind-specific settings. Kind is
// required and must be one of the known kinds; a VLESS inbound (panel-managed) carries no
// hysteria2 creds, and a hysteria2 inbound is validated in full.
func validateInboundKind(in entity.Inbound, editing bool) error {
	switch in.Kind {
	case entity.InboundKindVLESS:
		if in.Hysteria2 != nil {
			return entity.ErrValidationInboundSettings // vless carries no hysteria2 creds
		}

		return nil
	case entity.InboundKindHysteria2:
		if in.UDP != nil && !*in.UDP {
			return entity.ErrValidationHysteria2UDP
		}

		return validateHysteria2(in.Hysteria2, editing)
	default:
		return entity.ErrValidationInboundKind
	}
}

// bandwidthRe matches a hysteria2 up/down hint: a number with an optional unit
// (bps/kbps/mbps/gbps/tbps), e.g. "50 Mbps", "100mbps", or a bare "50" (Mbps).
var bandwidthRe = regexp.MustCompile(`(?i)^\d+\s*(bps|kbps|mbps|gbps|tbps)?$`)

// isBandwidth reports whether s is empty (up/down are optional) or a valid bandwidth hint.
func isBandwidth(s string) bool {
	s = strings.TrimSpace(s)
	return s == "" || bandwidthRe.MatchString(s)
}

// validateHysteria2 fully validates a hysteria2 inbound's creds: a password is required;
// Salamander is the only obfuscator and needs a password, so obfs (when set) must be
// "salamander" and obfs + obfs-password are all-or-nothing; up/down (when set) must be a
// bandwidth; SNI (when set) must be a valid host.
func validateHysteria2(h *entity.Hysteria2Settings, editing bool) error {
	if h == nil {
		return entity.ErrValidationInboundSettings // a hysteria2 inbound needs creds
	}

	// On edit the repository resolves omitted secrets inside the update transaction.
	if strings.TrimSpace(h.Password) == "" && (!editing || h.Password != "") {
		return entity.ErrValidationHysteria2Pass
	}

	obfs := strings.TrimSpace(h.Obfs)
	obfsPass := strings.TrimSpace(h.ObfsPassword)

	if obfs != "" && obfs != "salamander" {
		return entity.ErrValidationHysteria2Obfs
	}

	keepObfsPassword := editing && obfs != "" && h.ObfsPassword == ""
	if (obfs == "") != (obfsPass == "") && !keepObfsPassword {
		return entity.ErrValidationHysteria2Obfs // both together, or neither
	}

	if !isBandwidth(h.Up) || !isBandwidth(h.Down) {
		return entity.ErrValidationHysteria2Band
	}

	if s := strings.TrimSpace(h.SNI); s != "" && !isHostOrIP(s) {
		return entity.ErrValidationHysteria2SNI
	}

	return nil
}

// isRegistryName reports whether s is a valid node or inbound name: non-empty, ASCII letters/digits/-/space
// and country-flag emoji (regional indicators).
func isRegistryName(s string) bool {
	if s == "" {
		return false
	}

	for _, c := range s {
		if !isASCIIAlnum(c) && c != '-' && c != ' ' && !isRegionalIndicator(c) {
			return false
		}
	}

	return true
}

func isASCIIAlnum(c rune) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}

// isRegionalIndicator reports whether c is a regional-indicator symbol (a country flag is
// a pair of these).
func isRegionalIndicator(c rune) bool { return c >= 0x1F1E6 && c <= 0x1F1FF }

// validPanelURL reports whether s is a bare 3x-ui base URL: https?://host[:port], no
// path/query/fragment.
func validPanelURL(s string) bool {
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return false
	}

	if u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return false
	}

	if !isHostOrIP(u.Hostname()) {
		return false
	}

	if port := u.Port(); port != "" {
		if p, err := strconv.Atoi(port); err != nil || p < 1 || p > 65535 {
			return false
		}
	}

	return true
}

// panelBasePathRe allows only clean URL path characters so panel_base_path cannot
// inject query strings, fragments, userinfo, or traversal segments into the panel URL.
var panelBasePathRe = regexp.MustCompile(`^/[A-Za-z0-9/_-]*$`)

func validPanelBasePath(p string) bool {
	return panelBasePathRe.MatchString(p) && !strings.Contains(p, "..")
}

func canonicalPanelURL(s string) string {
	u, err := url.Parse(strings.TrimSpace(s))
	if err != nil {
		return strings.TrimRight(strings.TrimSpace(s), "/")
	}

	u.Scheme = strings.ToLower(u.Scheme)
	u.Host = strings.ToLower(u.Host)

	return strings.TrimRight(u.String(), "/")
}

func canonicalPanelPath(s string) string {
	p := strings.TrimSpace(s)
	if p == "" {
		return "/"
	}

	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}

	trimmed := strings.TrimRight(p, "/")
	if trimmed == "" {
		return "/"
	}

	return trimmed
}

// reservedProxyKeys cannot be overridden via custom inbound options because they
// define proxy identity, protocol, or routing-level UDP capability.
var reservedProxyKeys = map[string]bool{
	"name":          true,
	"type":          true,
	"server":        true,
	"port":          true,
	"uuid":          true,
	"password":      true,
	"obfs-password": true,
	"udp":           true,
}

// knownMapProxyKeys are rendered as nested maps by the Mihomo proxy renderer and
// cannot be overwritten with a bare scalar option (e.g. "xhttp-opts = auto").
var knownMapProxyKeys = map[string]bool{
	"xhttp-opts":   true,
	"reality-opts": true,
	"ws-opts":      true,
	"grpc-opts":    true,
}

// knownScalarProxyKeys are rendered as scalars or slices and cannot be treated as
// parent maps in dot-path options (e.g. "alpn.0 = h2", "tls.verify = false").
var knownScalarProxyKeys = map[string]bool{
	"alpn":               true,
	"tls":                true,
	"network":            true,
	"flow":               true,
	"servername":         true,
	"client-fingerprint": true,
	"sni":                true,
	"obfs":               true,
	"obfs-password":      true,
	"up":                 true,
	"down":               true,
}

func validateInboundOptions(opts []entity.ProxyOption) error {
	if len(opts) == 0 {
		return nil
	}

	seen := make(map[string]bool, len(opts))
	paths := make([]string, 0, len(opts))

	for _, opt := range opts {
		if !isValidOptionKey(opt.Key) {
			return entity.ErrValidationInboundOptions
		}

		root, _, hasChild := strings.Cut(opt.Key, ".")
		if reservedProxyKeys[root] {
			return entity.ErrValidationInboundOptions
		}

		if !hasChild && knownMapProxyKeys[root] {
			return entity.ErrValidationInboundOptions
		}

		if hasChild && knownScalarProxyKeys[root] {
			return entity.ErrValidationInboundOptions
		}

		if seen[opt.Key] {
			return entity.ErrValidationInboundOptions
		}

		seen[opt.Key] = true
		paths = append(paths, opt.Key)

		switch opt.Type {
		case entity.ProxyOptionString, "":
			// any string value is allowed (empty string is allowed if explicitly set, or non-empty)
			if opt.Value == "" {
				return entity.ErrValidationInboundOptions
			}
		case entity.ProxyOptionInt:
			if _, err := strconv.ParseInt(opt.Value, 10, 64); err != nil {
				return entity.ErrValidationInboundOptions
			}
		case entity.ProxyOptionBool:
			if opt.Value != "true" && opt.Value != "false" {
				return entity.ErrValidationInboundOptions
			}
		default:
			return entity.ErrValidationInboundOptions
		}
	}

	// Reject prefix collisions (e.g. setting both "xhttp-opts" and "xhttp-opts.mode").
	for i := range paths {
		prefix := paths[i] + "."
		for j := range paths {
			if i != j && strings.HasPrefix(paths[j], prefix) {
				return entity.ErrValidationInboundOptions
			}
		}
	}

	return nil
}

func isValidOptionKey(key string) bool {
	if key == "" {
		return false
	}

	for _, seg := range strings.Split(key, ".") {
		if seg == "" {
			return false
		}

		for _, c := range seg {
			if !isASCIIAlnum(c) && c != '-' && c != '_' {
				return false
			}
		}
	}

	return true
}

func isHostOrIP(s string) bool {
	if s == "" {
		return false
	}

	if net.ParseIP(s) != nil {
		return true
	}

	if len(s) > 253 {
		return false
	}

	for _, label := range strings.Split(s, ".") {
		if label == "" || len(label) > 63 || strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
			return false
		}

		for _, c := range label {
			if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && c != '-' {
				return false
			}
		}
	}

	return true
}
