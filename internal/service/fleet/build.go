package fleet

import (
	"github.com/postlog/subgen/internal/entity"
)

// panelSnapshot is one node's configured inbounds plus what its panel returned.
type panelSnapshot struct {
	node     entity.Node
	inbounds []entity.PanelInbound
}

type panelView int

const (
	subscriptionProxies panelView = iota
	trafficAndPresence
)

// buildFleet turns panel snapshots into the normalized fleet. For each configured
// node inbound it matches the panel inbound by port and emits one Proxy per
// enabled client, grouped under that client's subId. The proxy name is the inbound
// name (unique across the fleet).
func buildFleet(snaps []panelSnapshot, view panelView) *entity.Fleet {
	fleet := &entity.Fleet{
		Subs:             map[string]*entity.Subscriber{},
		ClientsByInbound: map[int64]map[string]bool{},
	}

	for _, s := range snaps {
		byPort := make(map[int]*entity.PanelInbound, len(s.inbounds))
		for i := range s.inbounds {
			in := &s.inbounds[i]
			// Only match VLESS panel inbounds: a 3x-ui panel can also host a Hysteria
			// inbound on the same port (e.g. 443/UDP alongside 443/TCP VLESS).
			if in.Protocol != "" && in.Protocol != entity.InboundKindVLESS {
				continue
			}

			if byPort[in.Port] == nil {
				byPort[in.Port] = in
			}
		}

		for _, cfg := range s.node.Inbounds {
			if cfg.IsHysteria2() {
				continue
			}

			pi := byPort[cfg.Port]

			// Record raw settings.clients presence for every inbound of this (reachable)
			// node — even disabled / not-on-panel ones — so health matches the prior
			// live check (which ignored Enable and keyed on email). A present-but-empty
			// set still marks the inbound as observed.
			set := fleet.ClientsByInbound[cfg.ID]
			if set == nil {
				set = map[string]bool{}
				fleet.ClientsByInbound[cfg.ID] = set
			}

			if pi != nil {
				for _, c := range pi.Clients {
					set[c.Email] = true
				}
			}

			if pi == nil || !pi.Enable {
				continue
			}

			var (
				base        entity.Proxy
				flowByEmail map[string]string
			)

			if view == subscriptionProxies {
				base = streamToProxy(cfg.Name, s.node.VPNHost, cfg.ClientPort(), pi.Stream)

				flowByEmail = make(map[string]string, len(pi.Clients))
				for _, c := range pi.Clients {
					flowByEmail[c.Email] = c.Flow
				}
			}

			for _, cs := range pi.Stats {
				if !cs.Enable || cs.SubID == "" {
					continue
				}

				sub := fleet.Subs[cs.SubID]
				if sub == nil {
					sub = &entity.Subscriber{SubID: cs.SubID}
					fleet.Subs[cs.SubID] = sub
				}

				if view == subscriptionProxies {
					v := *base.VLESS
					v.UUID, v.Flow = cs.UUID, flowByEmail[cs.Email]
					sub.AddEmail(cs.Email)
					sub.Proxies = append(sub.Proxies, entity.Proxy{Name: base.Name, InboundID: cfg.ID, UDPDisabled: cfg.UDP != nil && !*cfg.UDP, VLESS: &v, Options: base.Options})
				}

				sub.Up += cs.Up
				sub.Down += cs.Down

				if cs.Total > sub.Total {
					sub.Total = cs.Total
				}

				if cs.Expiry > sub.Expiry {
					sub.Expiry = cs.Expiry
				}
			}
		}
	}

	return fleet
}

// addHysteria2Inbounds adds proxies for hysteria2 inbounds. Access is granted exactly like
// VLESS — via user_connections (the admin decides who gets which inbound); the ONLY
// difference is the source of the proxy PARAMS: 3x-ui has no hysteria2, so instead of live
// panel client stats these come from the inbound's stored creds, and the subscribers from
// user_connections directly (subsByInbound) rather than from panel clients. One proxy per
// (subscriber, hysteria2 inbound).
func addHysteria2Inbounds(fleet *entity.Fleet, nodes []entity.Node, subsByInbound map[int64][]string) {
	for _, n := range nodes {
		for _, in := range n.Inbounds {
			if !in.IsHysteria2() || in.Hysteria2 == nil {
				continue
			}

			base := hysteria2Proxy(n, in)

			for _, subID := range subsByInbound[in.ID] {
				sub := fleet.Subs[subID]
				if sub == nil {
					sub = &entity.Subscriber{SubID: subID}
					fleet.Subs[subID] = sub
				}

				h := *base.Hysteria2 // copy the params per subscriber
				sub.Proxies = append(sub.Proxies, entity.Proxy{Name: base.Name, InboundID: base.InboundID, Hysteria2: &h, Options: base.Options})
			}
		}
	}
}

// hysteria2Proxy renders a static hysteria2 inbound as a plain mihomo hysteria2 node
// (Design A — identity is server-side, so no UUID). Server = the node's VPNHost, port =
// the inbound port, SNI defaults to VPNHost.
func hysteria2Proxy(n entity.Node, in entity.Inbound) entity.Proxy {
	h := in.Hysteria2

	sni := h.SNI
	if sni == "" {
		sni = n.VPNHost
	}

	return entity.Proxy{
		Name:      in.Name,
		InboundID: in.ID,
		Options:   in.Options,
		Hysteria2: &entity.Hysteria2Proxy{
			Server: n.VPNHost, Port: in.ClientPort(),
			Password: h.Password, Obfs: h.Obfs, ObfsPassword: h.ObfsPassword,
			SNI: sni, Up: h.Up, Down: h.Down,
		},
	}
}

// streamToProxy maps an inbound's decoded stream info onto a VLESS proxy template.
func streamToProxy(name, host string, port int, st entity.StreamInfo) entity.Proxy {
	return entity.Proxy{
		Name:    name,
		Options: st.Options,
		VLESS: &entity.VLESSProxy{
			Server: host, Port: port,
			Network: st.Network, Security: st.Security,
			PublicKey: st.PublicKey, ShortID: st.ShortID, ServerName: st.ServerName, Fingerprint: st.Fingerprint,
			SNI: st.SNI, ALPN: st.ALPN,
			WSPath: st.WSPath, WSHost: st.WSHost, GRPCService: st.GRPCService, XHTTP: st.XHTTP,
		},
	}
}
