// Package xuipanel executes subgen operations using the target panel's API contract.
package xuipanel

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/postlog/subgen/internal/entity"
)

const (
	versionTTL      = 5 * time.Minute
	maxCacheEntries = 64
)

type entry struct {
	ready   chan struct{}
	expires time.Time
	version string
	ops     operations
	err     error
}

type cacheKey struct {
	baseURL  string
	basePath string
	token    string
}

func targetKey(t entity.PanelTarget) cacheKey {
	return cacheKey{baseURL: t.BaseURL, basePath: t.BasePath, token: t.Token}
}

// Service shares discovery across callers to the same target, including concurrent batches.
type Service struct {
	client panelClient
	mu     sync.Mutex
	cache  map[cacheKey]*entry
	now    func() time.Time
}

func New(client panelClient) *Service {
	return &Service{client: client, cache: make(map[cacheKey]*entry), now: time.Now}
}

// CheckCompatibility refreshes the installed version before registering a panel.
func (s *Service) CheckCompatibility(ctx context.Context, t entity.PanelTarget) error {
	_, _, err := s.resolve(ctx, t, true)
	return err
}

// CheckVersion refreshes the target panel version and reports its version string and
// whether it satisfies subgen's minimum compatibility contract. Network/auth failures
// return a non-nil error; incompatible panels return (version, false, nil).
func (s *Service) CheckVersion(ctx context.Context, t entity.PanelTarget) (version string, compatible bool, err error) {
	_, ver, err := s.resolve(ctx, t, true)
	if err != nil {
		if errors.Is(err, entity.ErrUnsupportedPanelVersion) {
			return ver, false, nil
		}

		return "", false, err
	}

	return ver, true, nil
}

func (s *Service) resolve(ctx context.Context, t entity.PanelTarget, refresh bool) (operations, string, error) {
	key := targetKey(t)

	s.mu.Lock()
	now := s.now()

	e := s.cache[key]
	if e != nil && (e.expires.IsZero() || (!refresh && now.Before(e.expires))) {
		s.mu.Unlock()

		select {
		case <-ctx.Done():
			return operations{}, "", ctx.Err()
		case <-e.ready:
			return e.ops, e.version, e.err
		}
	}

	for k, v := range s.cache {
		if !v.expires.IsZero() && !now.Before(v.expires) {
			delete(s.cache, k)
		}
	}

	if len(s.cache) >= maxCacheEntries {
		var (
			evictKey cacheKey
			evictAt  time.Time
			found    bool
		)

		for k, v := range s.cache {
			if !v.expires.IsZero() && (!found || v.expires.Before(evictAt)) {
				evictKey = k
				evictAt = v.expires
				found = true
			}
		}

		if found {
			delete(s.cache, evictKey)
		}
	}

	e = &entry{ready: make(chan struct{})}
	s.cache[key] = e
	s.mu.Unlock()

	version, err := s.client.PanelVersion(ctx, t)
	if err != nil {
		err = fmt.Errorf("panel.PanelVersion: %w", err)
	} else {
		e.version = version
		e.ops, err = s.operationsFor(version)
	}

	s.mu.Lock()

	e.err = err
	if err != nil && !errors.Is(err, entity.ErrUnsupportedPanelVersion) {
		delete(s.cache, key)
	} else {
		e.expires = s.now().Add(versionTTL)
	}

	close(e.ready)
	s.mu.Unlock()

	return e.ops, e.version, err
}

func (s *Service) ListInbounds(ctx context.Context, t entity.PanelTarget) ([]entity.PanelInbound, error) {
	ops, _, err := s.resolve(ctx, t, false)
	if err != nil {
		return nil, err
	}

	return ops.listInbounds(ctx, t)
}

func (s *Service) InboundOptions(ctx context.Context, t entity.PanelTarget) ([]entity.PanelInbound, error) {
	ops, _, err := s.resolve(ctx, t, false)
	if err != nil {
		return nil, err
	}

	return ops.inboundOptions(ctx, t)
}

func (s *Service) ClientBinding(ctx context.Context, t entity.PanelTarget, email string) (entity.PanelClient, []int, error) {
	ops, _, err := s.resolve(ctx, t, false)
	if err != nil {
		return entity.PanelClient{}, nil, err
	}

	return ops.clientBinding(ctx, t, email)
}

func (s *Service) AddClient(ctx context.Context, t entity.PanelTarget, ids []int, cs entity.ClientSpec) error {
	ops, _, err := s.resolve(ctx, t, false)
	if err != nil {
		return err
	}

	return ops.addClient(ctx, t, ids, cs)
}

func (s *Service) DelClient(ctx context.Context, t entity.PanelTarget, email string) error {
	ops, _, err := s.resolve(ctx, t, false)
	if err != nil {
		return err
	}

	return ops.delClient(ctx, t, email)
}

func (s *Service) AttachClients(ctx context.Context, t entity.PanelTarget, emails []string, id int) ([]string, error) {
	ops, _, err := s.resolve(ctx, t, false)
	if err != nil {
		return nil, err
	}

	return ops.attachClients(ctx, t, emails, id)
}

func (s *Service) CreateClients(ctx context.Context, t entity.PanelTarget, clients []entity.ClientSpec, id int) ([]string, error) {
	ops, _, err := s.resolve(ctx, t, false)
	if err != nil {
		return nil, err
	}

	return ops.createClients(ctx, t, clients, id)
}
