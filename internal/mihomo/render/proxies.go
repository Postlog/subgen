package render

import (
	"strconv"

	"github.com/postlog/subgen/internal/entity"
)

// proxyToMap renders one proxy as a mihomo map. Exactly one protocol variant is set on the
// proxy — the renderer switches on it.
func proxyToMap(p entity.Proxy) map[string]any {
	if p.Hysteria2 != nil {
		return hysteria2ToMap(p.Name, p.Hysteria2)
	}

	m := vlessToMap(p.Name, p.VLESS)
	m["udp"] = !p.UDPDisabled

	return m
}

// vlessToMap renders a VLESS proxy. Only relevant keys are set.
func vlessToMap(name string, v *entity.VLESSProxy) map[string]any {
	m := map[string]any{
		"name":   name,
		"type":   "vless",
		"server": v.Server,
		"port":   v.Port,
		"uuid":   v.UUID.String(),
	}

	network := v.Network
	if network == "" {
		network = "tcp"
	}

	m["network"] = network
	if v.Flow != "" {
		m["flow"] = v.Flow
	}

	if v.PacketEncoding != "" {
		m["packet-encoding"] = v.PacketEncoding
	}

	switch v.Security {
	case "reality":
		m["tls"] = true
		m["servername"] = v.ServerName

		if v.Fingerprint != "" {
			m["client-fingerprint"] = v.Fingerprint
		}

		ro := map[string]any{
			"public-key":             v.PublicKey,
			"support-x25519mlkem768": true,
		}
		if v.ShortID != "" {
			ro["short-id"] = v.ShortID
		}

		m["reality-opts"] = ro
	case "tls":
		m["tls"] = true

		sni := v.SNI
		if sni == "" {
			sni = v.Server // panel left serverName blank -> SNI is the dialed host
		}

		m["servername"] = sni
		if v.Fingerprint != "" {
			m["client-fingerprint"] = v.Fingerprint
		}

		if len(v.ALPN) > 0 {
			m["alpn"] = v.ALPN
		}
	}

	switch network {
	case entity.NetworkXHTTP:
		if opts := xhttpOptsToMap(v.XHTTP); len(opts) > 0 {
			m["xhttp-opts"] = opts
		}
	case "ws":
		ws := map[string]any{}
		if v.WSPath != "" {
			ws["path"] = v.WSPath
		}

		if v.WSHost != "" {
			ws["headers"] = map[string]any{"Host": v.WSHost}
		}

		m["ws-opts"] = ws
	case "grpc":
		if v.GRPCService != "" {
			m["grpc-opts"] = map[string]any{"grpc-service-name": v.GRPCService}
		}
	}

	return m
}

func xhttpOptsToMap(x entity.XHTTPSettings) map[string]any {
	opts := map[string]any{}
	if x.Path != "" {
		opts["path"] = x.Path
	}

	if x.Host != "" {
		opts["host"] = x.Host
	}

	if x.Mode != "" {
		opts["mode"] = x.Mode
	}

	if x.XPaddingBytes != "" {
		opts["x-padding-bytes"] = x.XPaddingBytes
	}

	if reuse := xhttpReuseToMap(x.Reuse); len(reuse) > 0 {
		opts["reuse-settings"] = reuse
	}

	return opts
}

func xhttpReuseToMap(r entity.XHTTPReuseSettings) map[string]any {
	reuse := map[string]any{}
	if r.MaxConcurrency != "" {
		reuse["max-concurrency"] = r.MaxConcurrency
	}

	if r.MaxConnections != "" {
		reuse["max-connections"] = r.MaxConnections
	}

	if r.CMaxReuseTimes != "" {
		reuse["c-max-reuse-times"] = r.CMaxReuseTimes
	}

	if r.HMaxRequestTimes != "" {
		reuse["h-max-request-times"] = r.HMaxRequestTimes
	}

	if r.HMaxReusableSecs != "" {
		reuse["h-max-reusable-secs"] = r.HMaxReusableSecs
	}

	if r.HKeepAlivePeriod != "" {
		if n, err := strconv.Atoi(r.HKeepAlivePeriod); err == nil {
			reuse["h-keep-alive-period"] = n
		} else {
			reuse["h-keep-alive-period"] = r.HKeepAlivePeriod
		}
	}

	return reuse
}

// hysteria2ToMap renders a plain hysteria2 node (China dual-stack, Design A). No UUID and no
// dialer-proxy — identity is server-side (daemon port -> Xray inbound tag). SNI is already
// resolved (defaults to the node host). See docs/hysteria2.md.
func hysteria2ToMap(name string, h *entity.Hysteria2Proxy) map[string]any {
	m := map[string]any{
		"name":     name,
		"type":     "hysteria2",
		"udp":      true,
		"server":   h.Server,
		"port":     h.Port,
		"password": h.Password,
	}

	if h.Obfs != "" {
		m["obfs"] = h.Obfs
		if h.ObfsPassword != "" {
			m["obfs-password"] = h.ObfsPassword
		}
	}

	if h.SNI != "" {
		m["sni"] = h.SNI
	}

	if h.Up != "" {
		m["up"] = h.Up
	}

	if h.Down != "" {
		m["down"] = h.Down
	}

	return m
}
