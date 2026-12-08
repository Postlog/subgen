// Package proxies owns CRUD and validation for operator-configured outbound proxies.
package proxies

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/netproxy"
)

const maxProxyNameLen = 64

// Service manages outbound proxies and notifies fleet when routing changes.
type Service struct {
	repo  proxiesRepo
	fleet fleetService
}

// New builds the outbound proxies service.
func New(repo proxiesRepo, fleet fleetService) *Service {
	return &Service{repo: repo, fleet: fleet}
}

// List returns all outbound proxies with their bindings.
func (s *Service) List(ctx context.Context) ([]entity.OutboundProxy, error) {
	list, err := s.repo.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("proxies.List: %w", err)
	}

	return list, nil
}

// Get returns one outbound proxy by id with its bindings, or entity.ErrProxyNotFound.
func (s *Service) Get(ctx context.Context, id int64) (entity.OutboundProxy, error) {
	p, err := s.repo.Get(ctx, id)
	if err != nil {
		return entity.OutboundProxy{}, fmt.Errorf("proxies.Get: %w", err)
	}

	return p, nil
}

// ListMirroredProviders returns all external mirrored rule-providers selectable in the UI.
func (s *Service) ListMirroredProviders(ctx context.Context) ([]entity.MirroredProviderOption, error) {
	opts, err := s.repo.ListMirroredProviders(ctx)
	if err != nil {
		return nil, fmt.Errorf("proxies.ListMirroredProviders: %w", err)
	}

	return opts, nil
}

// Save validates and persists an outbound proxy (create when ID <= 0, else update).
func (s *Service) Save(ctx context.Context, p entity.OutboundProxy) (int64, error) {
	if err := validate(&p); err != nil {
		return 0, err
	}

	if p.ID <= 0 {
		id, err := s.repo.Create(ctx, p)
		if err != nil {
			return 0, fmt.Errorf("proxies.Create: %w", err)
		}

		s.invalidate()

		return id, nil
	}

	if err := s.repo.Update(ctx, p); err != nil {
		return 0, fmt.Errorf("proxies.Update: %w", err)
	}

	s.invalidate()

	return p.ID, nil
}

// Delete removes an outbound proxy.
func (s *Service) Delete(ctx context.Context, id int64) error {
	if err := s.repo.Delete(ctx, id); err != nil {
		return fmt.Errorf("proxies.Delete: %w", err)
	}

	s.invalidate()

	return nil
}

// Test probes rawURL without persisting anything and returns the handshake latency.
func (s *Service) Test(ctx context.Context, rawURL string) (time.Duration, error) {
	rawURL = strings.TrimSpace(rawURL)
	if err := netproxy.ValidateURL(rawURL); err != nil {
		return 0, entity.ErrValidationProxyURL
	}

	return netproxy.Probe(ctx, rawURL)
}

// ResolveRuleProviderProxyURL picks one enabled outbound proxy URL uniformly at random
// for a rule-provider check: explicit proxyIDs (when non-nil, including empty = direct)
// take precedence over saved bindings for (configID, providerName).
func (s *Service) ResolveRuleProviderProxyURL(ctx context.Context, proxyIDs []int64, configID int64, providerName string) (string, error) {
	if proxyIDs != nil {
		urls, err := s.repo.EnabledURLsByIDs(ctx, proxyIDs)
		if err != nil {
			return "", fmt.Errorf("proxies.EnabledURLsByIDs: %w", err)
		}

		return netproxy.PickRandom(urls), nil
	}

	name := strings.TrimSpace(providerName)
	if configID <= 0 || name == "" {
		return "", nil
	}

	urls, err := s.repo.EnabledURLsByRuleProvider(ctx, configID, name)
	if err != nil {
		return "", fmt.Errorf("proxies.EnabledURLsByRuleProvider: %w", err)
	}

	return netproxy.PickRandom(urls), nil
}

// ComposeURLForProxy builds the final proxy URL from bare rawURL + username + password.
// When keepSavedPassword is true and id > 0, the stored password is preserved ONLY if the
// target scheme/host/port did not change; changing the endpoint while omitting password on
// a proxy that has a stored password returns entity.ErrValidationProxyPasswordRequired.
func (s *Service) ComposeURLForProxy(ctx context.Context, id int64, rawURL, username, password string, keepSavedPassword bool) (string, error) {
	rawURL = strings.TrimSpace(rawURL)

	if keepSavedPassword && id > 0 {
		prev, err := s.repo.Get(ctx, id)
		if err != nil {
			return "", fmt.Errorf("proxies.Get: %w", err)
		}

		_, _, prevPass := netproxy.SplitURL(prev.URL)
		if prevPass != "" {
			if !netproxy.SameEndpoint(rawURL, prev.URL) {
				return "", entity.ErrValidationProxyPasswordRequired
			}

			password = prevPass
		}
	}

	composed, err := netproxy.ComposeURL(rawURL, username, password)
	if err != nil {
		return "", entity.ErrValidationProxyURL
	}

	return composed, nil
}

func (s *Service) invalidate() {
	if s.fleet != nil {
		s.fleet.InvalidateObservations()
	}
}

func validate(p *entity.OutboundProxy) error {
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" || utf8.RuneCountInString(p.Name) > maxProxyNameLen {
		return entity.ErrValidationProxyName
	}

	p.URL = strings.TrimSpace(p.URL)
	if err := netproxy.ValidateURL(p.URL); err != nil {
		return entity.ErrValidationProxyURL
	}

	p.NodeIDs = dedupeNodeIDs(p.NodeIDs)
	p.RuleProviders = dedupeRuleProviders(p.RuleProviders)

	return nil
}

func dedupeNodeIDs(in []int64) []int64 {
	if len(in) == 0 {
		return nil
	}

	seen := make(map[int64]struct{}, len(in))
	out := make([]int64, 0, len(in))

	for _, id := range in {
		if id <= 0 {
			continue
		}

		if _, ok := seen[id]; ok {
			continue
		}

		seen[id] = struct{}{}
		out = append(out, id)
	}

	slices.Sort(out)

	return out
}

func dedupeRuleProviders(in []entity.RuleProviderTarget) []entity.RuleProviderTarget {
	if len(in) == 0 {
		return nil
	}

	seen := make(map[entity.RuleProviderTarget]struct{}, len(in))
	out := make([]entity.RuleProviderTarget, 0, len(in))

	for _, rp := range in {
		rp.Name = strings.TrimSpace(rp.Name)
		if rp.ConfigID <= 0 || rp.Name == "" {
			continue
		}

		if _, ok := seen[rp]; ok {
			continue
		}

		seen[rp] = struct{}{}
		out = append(out, rp)
	}

	return out
}
