// Package fleet resolves subscription proxies from stored assignments and collects live panel observations.
package fleet

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/postlog/subgen/internal/entity"
)

// Service fetches every node's inbounds and assembles the fleet.
type Service struct {
	client  panelService
	nodes   nodesRepo
	conns   connsRepo
	usageMu sync.RWMutex
	usage   map[string]usageCounters
}

// New builds the fleet service.
func New(client panelService, nodes nodesRepo, conns connsRepo) *Service {
	return &Service{client: client, nodes: nodes, conns: conns}
}

// Fleet lists every node's inbounds and assembles the fleet, fresh on every call.
func (s *Service) Fleet(ctx context.Context) (*entity.Fleet, error) {
	fleet, nodes, err := s.panels(ctx)
	if err != nil {
		return nil, err
	}

	if len(nodes) > 0 && len(fleet.UnreachableNodes) == len(nodes) {
		return nil, errors.New("all panels failed")
	}

	// hysteria2 inbounds aren't on 3x-ui (Xray has no hysteria2), so their proxies come
	// from the DB, not the panel: subscribers from user_connections (same access model as
	// VLESS — the admin decides), params from the inbound's stored creds.
	subs, err := s.conns.InboundSubscribers(ctx)
	if err != nil {
		return nil, fmt.Errorf("conns.InboundSubscribers: %w", err)
	}

	addHysteria2Inbounds(fleet, nodes, subs)

	return fleet, nil
}

// PanelFleet returns live counters and presence, including partial or empty observations.
func (s *Service) PanelFleet(ctx context.Context) (*entity.Fleet, error) {
	fleet, _, err := s.panels(ctx)
	if err == nil && len(fleet.UnreachableNodes) == 0 {
		usage := make(map[string]usageCounters, len(fleet.Subs))
		for id, sub := range fleet.Subs {
			usage[id] = usageCounters{sub.Up, sub.Down, sub.Total, sub.Expiry}
		}

		s.usageMu.Lock()
		s.usage = usage
		s.usageMu.Unlock()
	}

	return fleet, err
}

func (s *Service) panels(ctx context.Context) (*entity.Fleet, []entity.Node, error) {
	nodes, err := s.nodes.List(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("nodes.List: %w", err)
	}

	return readPanels(ctx, s.client, nodes), nodes, ctx.Err()
}

func readPanels(ctx context.Context, client panelService, nodes []entity.Node) *entity.Fleet {
	// Each worker owns a slot. Collect results in registry order to keep proxy order stable.
	results := make([]panelSnapshot, len(nodes))
	failures := make([]error, len(nodes))

	var workers sync.WaitGroup

	for i, node := range nodes {
		workers.Go(func() {
			readCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
			defer cancel()

			inbounds, err := client.ListInbounds(readCtx, target(node))
			results[i] = panelSnapshot{node: node, inbounds: inbounds}
			failures[i] = err
		})
	}

	workers.Wait()

	var (
		unreachable []string
		snaps       []panelSnapshot
	)

	for i, result := range results {
		if err := failures[i]; err != nil {
			slog.Warn("service fleet: panel unreachable, skipping", "node", result.node.Name, "err", err)
			unreachable = append(unreachable, result.node.Name)

			continue
		}

		snaps = append(snaps, result)
	}

	fleet := buildFleet(snaps)
	fleet.UnreachableNodes = unreachable

	return fleet
}

func target(n entity.Node) entity.PanelTarget {
	return entity.PanelTarget{BaseURL: n.PanelBaseURL, BasePath: n.PanelBasePath, Token: n.Token}
}
