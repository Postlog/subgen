package fleet

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/postlog/subgen/internal/entity"
)

type usageCounters struct{ up, down, total, expiry int64 }

type localProxyState int

const (
	localProxyReady localProxyState = iota
	localProxyPending
	localProxyLegacy
)

// BuildLocalSubscriber builds a subscriber solely from stored node/inbound settings and
// provisioned credentials. It returns complete=false when any assignment still requires
// a live 3x-ui panel read (missing stored VLESS settings or client UUID).
func BuildLocalSubscriber(subID string, rows []entity.SubscriptionInbound) (*entity.Subscriber, bool, error) {
	sub := &entity.Subscriber{SubID: subID, Proxies: make([]entity.Proxy, 0, len(rows))}

	for _, r := range rows {
		p, state, err := buildLocalProxy(r)
		if err != nil {
			return nil, false, err
		}

		switch state {
		case localProxyReady:
			sub.Proxies = append(sub.Proxies, p)
		case localProxyPending:
			continue
		case localProxyLegacy:
			return nil, false, nil
		}
	}

	return sub, true, nil
}

func buildLocalProxy(r entity.SubscriptionInbound) (entity.Proxy, localProxyState, error) {
	in := r.Inbound

	switch {
	case in.IsHysteria2():
		if in.Hysteria2 == nil {
			return entity.Proxy{}, localProxyLegacy, entity.ErrValidationInboundSettings
		}

		p := hysteria2Proxy(entity.Node{VPNHost: r.Host}, in)
		p.InboundID = in.ID
		p.UDPDisabled = in.UDP != nil && !*in.UDP

		return p, localProxyReady, nil
	case r.Pending:
		return entity.Proxy{}, localProxyPending, nil
	case in.VLESS != nil && r.UUID != uuid.Nil:
		p := streamToProxy(in.Name, r.Host, in.ClientPort(), in.VLESS.StreamInfo)
		p.VLESS.UUID, p.VLESS.Flow = r.UUID, r.Flow
		p.Options = in.Options
		p.InboundID = in.ID
		p.UDPDisabled = in.UDP != nil && !*in.UDP

		return p, localProxyReady, nil
	default:
		return entity.Proxy{}, localProxyLegacy, nil
	}
}

// Subscriber renders stored bindings locally. Only assignments predating local settings
// or credentials need a live read, limited to the affected panels and inbound IDs.
func (s *Service) Subscriber(ctx context.Context, user entity.User) (*entity.Subscriber, bool, error) {
	rows, err := s.nodes.SubscriptionInbounds(ctx, user.ID)
	if err != nil {
		return nil, false, fmt.Errorf("nodes.SubscriptionInbounds: %w", err)
	}

	sub := &entity.Subscriber{SubID: user.SubID}

	var legacy []entity.Node

	byNode := map[int64]int{}
	proxies := map[int64]entity.Proxy{}
	settings := map[int64]entity.SubscriptionInbound{}

	for _, r := range rows {
		p, state, err := buildLocalProxy(r)
		if err != nil {
			return nil, false, err
		}

		switch state {
		case localProxyReady:
			proxies[r.Inbound.ID] = p
		case localProxyPending:
			continue
		case localProxyLegacy:
			i, ok := byNode[r.NodeID]
			if !ok {
				i = len(legacy)
				byNode[r.NodeID] = i
				legacy = append(legacy, entity.Node{ID: r.NodeID, Name: r.NodeName, VPNHost: r.Host, PanelBaseURL: r.Target.BaseURL, PanelBasePath: r.Target.BasePath, Token: r.Target.Token})
			}

			legacy[i].Inbounds = append(legacy[i].Inbounds, r.Inbound)
			settings[r.Inbound.ID] = r
		}
	}

	s.mu.RLock()
	usage, hasUsage := s.usage[user.SubID]
	s.mu.RUnlock()

	if len(legacy) > 0 {
		f, err := s.readLegacyPanels(ctx, legacy)
		if err != nil {
			return nil, false, err
		}

		if len(f.UnreachableNodes) == len(legacy) && len(proxies) == 0 {
			return nil, false, errors.New("all assigned panels failed")
		}

		if observed := f.Sub(user.SubID); observed != nil {
			for _, p := range observed.Proxies {
				r := settings[p.InboundID]
				if v := r.Inbound.VLESS; v != nil {
					base := streamToProxy(p.Name, r.Host, r.Inbound.ClientPort(), v.StreamInfo)
					base.VLESS.UUID, base.VLESS.Flow = p.VLESS.UUID, p.VLESS.Flow
					p.VLESS = base.VLESS
					p.Options = r.Inbound.Options
				} else if len(r.Inbound.Options) > 0 {
					p.Options = append(append([]entity.ProxyOption(nil), p.Options...), r.Inbound.Options...)
				}

				proxies[p.InboundID] = p
			}

			if len(f.UnreachableNodes) == 0 && len(settings) == len(rows) {
				usage, hasUsage = usageCounters{observed.Up, observed.Down, observed.Total, observed.Expiry}, true
			}
		}
	}

	for _, r := range rows {
		if p, ok := proxies[r.Inbound.ID]; ok {
			p.InboundID = r.Inbound.ID
			p.UDPDisabled = r.Inbound.UDP != nil && !*r.Inbound.UDP
			sub.Proxies = append(sub.Proxies, p)
		}
	}

	sub.Up, sub.Down, sub.Total, sub.Expiry = usage.up, usage.down, usage.total, usage.expiry

	return sub, hasUsage, nil
}

// readLegacyPanels deduplicates concurrent legacy panel reads targeting the same set of
// nodes (e.g. a Mihomo client refreshing N proxy-providers simultaneously).
func (s *Service) readLegacyPanels(ctx context.Context, legacy []entity.Node) (*entity.Fleet, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	ids := make([]int64, len(legacy))
	for i, n := range legacy {
		ids[i] = n.ID
	}

	slices.Sort(ids)

	var b strings.Builder

	for i, id := range ids {
		if i > 0 {
			b.WriteByte(',')
		}

		b.WriteString(strconv.FormatInt(id, 10))
	}

	ch := s.legacyFlight.DoChan(b.String(), func() (any, error) {
		// Detach caller cancellation so one dropped HTTP request does not abort sibling
		// callers sharing the same in-flight panel read (readPanels enforces its own 3s
		// per-node timeout).
		return readPanels(context.WithoutCancel(ctx), s.client, legacy, subscriptionProxies), nil
	})

	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case res := <-ch:
		return res.Val.(*entity.Fleet), res.Err
	}
}
