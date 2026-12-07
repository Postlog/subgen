package fleet

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/postlog/subgen/internal/entity"
)

type usageCounters struct{ up, down, total, expiry int64 }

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
		in := r.Inbound
		switch {
		case in.IsHysteria2():
			if in.Hysteria2 == nil {
				return nil, false, entity.ErrValidationInboundSettings
			}

			proxies[in.ID] = hysteria2Proxy(entity.Node{VPNHost: r.Host}, in)
		case r.Pending:
			continue
		case in.VLESS != nil && r.UUID != uuid.Nil:
			p := streamToProxy(in.Name, r.Host, in.Port, in.VLESS.StreamInfo)
			p.VLESS.UUID, p.VLESS.Flow = r.UUID, r.Flow
			p.Options = in.Options
			proxies[in.ID] = p
		default:
			i, ok := byNode[r.NodeID]
			if !ok {
				i = len(legacy)
				byNode[r.NodeID] = i
				legacy = append(legacy, entity.Node{ID: r.NodeID, Name: r.NodeName, VPNHost: r.Host, PanelBaseURL: r.Target.BaseURL, PanelBasePath: r.Target.BasePath, Token: r.Target.Token})
			}

			legacy[i].Inbounds = append(legacy[i].Inbounds, in)
			settings[in.ID] = r
		}
	}

	s.mu.RLock()
	usage, hasUsage := s.usage[user.SubID]
	s.mu.RUnlock()

	if len(legacy) > 0 {
		f := readPanels(ctx, s.client, legacy, subscriptionProxies)
		if err := ctx.Err(); err != nil {
			return nil, false, err
		}

		if len(f.UnreachableNodes) == len(legacy) && len(proxies) == 0 {
			return nil, false, errors.New("all assigned panels failed")
		}

		if observed := f.Sub(user.SubID); observed != nil {
			for _, p := range observed.Proxies {
				r := settings[p.InboundID]
				if v := r.Inbound.VLESS; v != nil {
					base := streamToProxy(p.Name, r.Host, r.Inbound.Port, v.StreamInfo)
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
