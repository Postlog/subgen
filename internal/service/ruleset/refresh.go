package ruleset

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/mihomo"
	"github.com/postlog/subgen/internal/netproxy"
)

const defaultTTL = 24 * time.Hour

// RefreshDue runs one pass. Process one source at a time to bound memory while
// validating large providers on small hosts. Independent failures are reported together.
func (m *Mirror) RefreshDue(ctx context.Context) error {
	providers, err := m.routing.MirroredProviders(ctx)
	if err != nil {
		return fmt.Errorf("list mirrored providers: %w", err)
	}

	type source struct {
		provider mihomo.RuleProvider
		owners   []mihomo.RuleProvider
		ttl      time.Duration
	}

	sources := make(map[string]source, len(providers))
	for _, p := range providers {
		ttl := defaultTTL
		if p.MirrorInterval > 0 {
			ttl = time.Duration(p.MirrorInterval) * time.Second
		}

		path := m.path(p)
		current, ok := sources[path]

		if !ok {
			sources[path] = source{provider: p, owners: []mihomo.RuleProvider{p}, ttl: ttl}
			continue
		}

		current.owners = append(current.owners, p)
		if ttl < current.ttl {
			current.provider = p
			current.ttl = ttl
		}

		sources[path] = current
	}

	var failures []error

	for path, s := range sources {
		if err := ctx.Err(); err != nil {
			return err
		}

		if err := m.update(ctx, s.provider, s.owners, path, s.ttl); err != nil {
			failures = append(failures, fmt.Errorf("refresh %s: %w", s.provider.File(), err))
		}
	}

	return errors.Join(failures...)
}

// ttl == 0 is a cold API read: any existing copy satisfies it, even if stale.
func (m *Mirror) update(ctx context.Context, p mihomo.RuleProvider, owners []mihomo.RuleProvider, path string, ttl time.Duration) error {
	if ok, err := usable(path, ttl); err != nil || ok {
		return err
	}

	if err := os.MkdirAll(m.dir, 0o700); err != nil {
		return err
	}

	lock, err := lockSource(ctx, path+".lock")
	if err != nil {
		return err
	}
	defer lock.Close() // closing the descriptor releases the advisory lock

	if ok, err := usable(path, ttl); err != nil || ok {
		return err
	}

	// A byte in the lock file records the last origin failure. Both callers
	// honor its timestamp so waiters share failures as well as successes.
	info, err := lock.Stat()
	if err != nil {
		return err
	}

	if info.Size() > 0 && time.Since(info.ModTime()) < 5*time.Second {
		return entity.ErrMirrorUnavailable
	}

	fetchCtx := ctx
	if m.proxies != nil {
		proxyURLs, err := m.resolveProxyURLs(ctx, owners)
		if err != nil {
			return fmt.Errorf("resolve proxies: %w", err)
		}

		fetchCtx = netproxy.WithProxyURL(ctx, netproxy.PickRandom(proxyURLs))
	}

	err = m.publish(fetchCtx, p.URL, p.Format, path)
	if err == nil {
		return nil
	}

	if ctx.Err() != nil {
		return ctx.Err()
	}

	if errors.Is(err, entity.ErrMirrorUnavailable) {
		if _, writeErr := lock.WriteAt([]byte{1}, 0); writeErr != nil {
			return errors.Join(err, writeErr)
		}
	}

	return err
}

func usable(path string, ttl time.Duration) (bool, error) {
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}

	if err != nil {
		return false, err
	}

	return ttl == 0 || time.Since(info.ModTime()) < ttl, nil
}

func (m *Mirror) resolveProxyURLs(ctx context.Context, owners []mihomo.RuleProvider) ([]string, error) {
	seen := make(map[string]struct{})

	var out []string

	for _, owner := range owners {
		urls, err := m.proxies.EnabledURLsByRuleProvider(ctx, owner.ConfigID, owner.Name)
		if err != nil {
			return nil, err
		}

		for _, u := range urls {
			if _, ok := seen[u]; ok {
				continue
			}

			seen[u] = struct{}{}
			out = append(out, u)
		}
	}

	return out, nil
}
