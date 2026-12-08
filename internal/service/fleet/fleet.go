// Package fleet resolves subscription proxies from stored assignments and collects live panel observations.
package fleet

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/postlog/subgen/internal/entity"
)

type fleetFlight struct {
	ready chan struct{}
	fleet *entity.Fleet
	err   error
}

// Service fetches every node's inbounds and assembles the fleet.
type Service struct {
	client       panelService
	nodes        nodesRepo
	conns        connsRepo
	mu           sync.RWMutex
	observation  *observation
	inFlight     *fleetFlight
	lastClientI  time.Time
	legacyFlight singleflight.Group

	usage map[string]usageCounters
}

// New builds the fleet service.
func New(client panelService, nodes nodesRepo, conns connsRepo) *Service {
	return &Service{client: client, nodes: nodes, conns: conns}
}

// Fleet lists every node's inbounds and assembles the fleet, coalescing concurrent
// callers onto one in-flight panel scan to prevent panel stampedes.
func (s *Service) Fleet(ctx context.Context) (*entity.Fleet, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.mu.Lock()

	flight := s.inFlight
	if flight == nil {
		flight = &fleetFlight{ready: make(chan struct{})}
		s.inFlight = flight

		go func(f *fleetFlight) {
			fetchCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
			defer cancel()

			fl, err := s.fetchFleet(fetchCtx)

			s.mu.Lock()

			f.fleet, f.err = fl, err
			if s.inFlight == f {
				s.inFlight = nil
			}

			close(f.ready)
			s.mu.Unlock()
		}(flight)
	}
	s.mu.Unlock()

	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-flight.ready:
		return flight.fleet, flight.err
	}
}

func (s *Service) fetchFleet(ctx context.Context) (*entity.Fleet, error) {
	fleet, nodes, err := s.panels(ctx, subscriptionProxies)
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

func (s *Service) panels(ctx context.Context, view panelView) (*entity.Fleet, []entity.Node, error) {
	nodes, err := s.nodes.List(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("nodes.List: %w", err)
	}

	return readPanels(ctx, s.client, nodes, view), nodes, ctx.Err()
}

func readPanels(ctx context.Context, client panelService, nodes []entity.Node, view panelView) *entity.Fleet {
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

	fleet := buildFleet(snaps, view)
	fleet.UnreachableNodes = unreachable

	return fleet
}

func target(n entity.Node) entity.PanelTarget {
	return entity.PanelTarget{BaseURL: n.PanelBaseURL, BasePath: n.PanelBasePath, Token: n.Token, ProxyURLs: n.ProxyURLs}
}
