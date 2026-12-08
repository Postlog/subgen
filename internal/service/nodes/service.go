// Package nodes is the service that owns node create/update/delete: it validates the
// node (returning entity.ErrValidation* sentinels) and persists via the nodes repository.
// A removed/deleted inbound that is still referenced is refused by the database FK
// (RESTRICT) and surfaces from the repository as entity.ErrInboundReferenced — there is no
// pre-check here. Conflicts (name/inbound already used on the node) surface as entity
// sentinels from the repo. Handlers stay thin — they map these to user-facing responses.
package nodes

import (
	"context"
	"fmt"
	"time"

	"github.com/postlog/subgen/internal/entity"
)

// Service owns node operations over the nodes repository.
type Service struct {
	nodes   nodesRepo
	panel   panelService
	fleet   fleetService
	proxies proxyStore
}

// New builds the service.
func New(nodes nodesRepo, panel panelService, fleet fleetService, proxies proxyStore) *Service {
	return &Service{nodes: nodes, panel: panel, fleet: fleet, proxies: proxies}
}

// Save validates a node and persists it: create when n.ID == 0, else update. Returns the
// node id. A name/inbound clash surfaces as entity.ErrNodeNameTaken / ErrInboundDuplicate;
// dropping an inbound still referenced surfaces as entity.ErrInboundReferenced (the FK).
func (s *Service) Save(ctx context.Context, n entity.Node) (int64, error) {
	if err := validateNode(&n); err != nil {
		return 0, err
	}

	if n.ProxyIDs != nil && s.proxies != nil {
		urls, err := s.proxies.EnabledURLsByIDs(ctx, n.ProxyIDs)
		if err != nil {
			return 0, fmt.Errorf("proxies.EnabledURLsByIDs: %w", err)
		}

		n.ProxyURLs = urls
	}

	if n.ID <= 0 {
		target := entity.PanelTarget{BaseURL: n.PanelBaseURL, BasePath: n.PanelBasePath, Token: n.Token, ProxyURLs: n.ProxyURLs}
		checkCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		err := s.panel.CheckCompatibility(checkCtx, target)

		cancel()

		if err != nil {
			return 0, fmt.Errorf("%w: %w", entity.ErrPanelVersionCheck, err)
		}
	}

	var previous *entity.Node

	if n.ID > 0 && n.Token == "" {
		prev, err := s.nodes.Get(ctx, n.ID)
		if err != nil {
			return 0, fmt.Errorf("nodes.Get: %w", err)
		}

		// Never reuse a stored 3x-ui Bearer token against a modified panel endpoint:
		// changing panel URL or base path requires supplying a fresh token explicitly.
		if canonicalPanelURL(n.PanelBaseURL) != canonicalPanelURL(prev.PanelBaseURL) ||
			canonicalPanelPath(n.PanelBasePath) != canonicalPanelPath(prev.PanelBasePath) {
			return 0, entity.ErrValidationPanelTokenRequired
		}

		previous = prev
	}

	if err := s.resolveVLESS(ctx, &n, previous); err != nil {
		return 0, err
	}

	if n.ID <= 0 {
		id, err := s.nodes.Create(ctx, n)
		if err != nil {
			return 0, fmt.Errorf("nodes.Create: %w", err)
		}

		if n.ProxyIDs != nil && s.proxies != nil {
			if err := s.proxies.SetNodeProxies(ctx, id, n.ProxyIDs); err != nil {
				return 0, fmt.Errorf("proxies.SetNodeProxies: %w", err)
			}
		}

		s.fleet.InvalidateObservations()

		return id, nil
	}

	if err := s.nodes.Update(ctx, n.ID, n, n.Token != ""); err != nil {
		return 0, fmt.Errorf("nodes.Update: %w", err)
	}

	if n.ProxyIDs != nil && s.proxies != nil {
		if err := s.proxies.SetNodeProxies(ctx, n.ID, n.ProxyIDs); err != nil {
			return 0, fmt.Errorf("proxies.SetNodeProxies: %w", err)
		}
	}

	s.fleet.InvalidateObservations()

	return n.ID, nil
}

// Delete removes a node. A node whose inbound is still referenced is refused by the FK and
// surfaces as entity.ErrInboundReferenced.
func (s *Service) Delete(ctx context.Context, id int64) error {
	if err := s.nodes.Delete(ctx, id); err != nil {
		return fmt.Errorf("nodes.Delete: %w", err)
	}

	s.fleet.InvalidateObservations()

	return nil
}
