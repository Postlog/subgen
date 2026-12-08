package ruleset

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sort"
	"time"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/mihomo"
	"github.com/postlog/subgen/internal/netproxy"
)

const defaultTTL = 24 * time.Hour

// RefreshDue runs one scheduled refresh pass over all mirrored providers whose TTL has
// elapsed. Independent failures are joined.
func (m *Mirror) RefreshDue(ctx context.Context) error {
	results, err := m.Refresh(ctx, entity.MirrorRefreshOptions{})
	if err != nil {
		return err
	}

	var failures []error

	for _, r := range results {
		if r.Status == "failed" {
			if r.Err != nil {
				failures = append(failures, fmt.Errorf("refresh %s: %w", r.File, r.Err))
			} else {
				failures = append(failures, fmt.Errorf("refresh %s: %s", r.File, r.Error))
			}
		}
	}

	return errors.Join(failures...)
}

// Refresh updates mirrored providers matching opts sequentially (bounded memory on small
// hosts) and returns a structured per-source report.
func (m *Mirror) Refresh(ctx context.Context, opts entity.MirrorRefreshOptions) ([]entity.MirrorRefreshResult, error) {
	select {
	case m.refreshSem <- struct{}{}:
		defer func() { <-m.refreshSem }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	providers, err := m.routing.MirroredProviders(ctx)
	if err != nil {
		return nil, fmt.Errorf("list mirrored providers: %w", err)
	}

	type source struct {
		provider mihomo.RuleProvider
		owners   []mihomo.RuleProvider
		ttl      time.Duration
	}

	sources := make(map[string]source, len(providers))
	for _, p := range providers {
		if opts.ConfigID != nil && *opts.ConfigID > 0 && p.ConfigID != *opts.ConfigID {
			continue
		}

		if opts.ProviderName != "" && p.Name != opts.ProviderName {
			continue
		}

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

	paths := make([]string, 0, len(sources))
	for path := range sources {
		paths = append(paths, path)
	}

	sort.Strings(paths)

	var proxyMap map[entity.RuleProviderTarget][]string
	if m.proxies != nil && len(paths) > 0 {
		proxyMap, err = m.proxies.EnabledURLsByRuleProviders(ctx)
		if err != nil {
			return nil, fmt.Errorf("load rule-provider proxies: %w", err)
		}
	}

	results := make([]entity.MirrorRefreshResult, 0, len(paths))

	for _, path := range paths {
		if err := ctx.Err(); err != nil {
			return results, err
		}

		s := sources[path]
		start := time.Now()
		res := entity.MirrorRefreshResult{
			ConfigID: s.provider.ConfigID,
			Name:     s.provider.Name,
			File:     s.provider.File(),
		}

		if !opts.Force {
			if ok, err := usable(path, s.ttl); err == nil && ok {
				res.Status = "skipped_fresh"
				if fi, statErr := os.Stat(path); statErr == nil {
					res.SizeBytes = fi.Size()
				}

				res.DurationMS = time.Since(start).Milliseconds()
				results = append(results, res)

				continue
			}
		}

		ttl := s.ttl
		if opts.Force {
			// Negative TTL forces an unconditional fetch regardless of file mtime.
			ttl = -1
		}

		err := m.update(ctx, s.provider, s.owners, path, ttl, proxyMap)
		res.DurationMS = time.Since(start).Milliseconds()

		if err != nil {
			res.Status = "failed"
			res.Error = err.Error()
			res.Err = err
		} else {
			res.Status = "refreshed"
			if fi, statErr := os.Stat(path); statErr == nil {
				res.SizeBytes = fi.Size()
			}
		}

		results = append(results, res)
	}

	return results, nil
}

// ttl == 0 is a cold API read: any existing copy satisfies it, even if stale.
// ttl < 0 forces an unconditional refresh.
func (m *Mirror) update(ctx context.Context, p mihomo.RuleProvider, owners []mihomo.RuleProvider, path string, ttl time.Duration, proxyMap map[entity.RuleProviderTarget][]string) error {
	if ttl >= 0 {
		if ok, err := usable(path, ttl); err != nil || ok {
			return err
		}
	}

	if err := os.MkdirAll(m.dir, 0o700); err != nil {
		return err
	}

	lock, err := lockSource(ctx, path+".lock")
	if err != nil {
		return err
	}
	defer lock.Close() // closing the descriptor releases the advisory lock

	if ttl >= 0 {
		if ok, err := usable(path, ttl); err != nil || ok {
			return err
		}
	}

	// A byte in the lock file records the last origin failure. Both callers
	// honor its timestamp so waiters share failures as well as successes.
	info, err := lock.Stat()
	if err != nil {
		return err
	}

	if ttl >= 0 && info.Size() > 0 && time.Since(info.ModTime()) < 5*time.Second {
		return entity.ErrMirrorUnavailable
	}

	fetchCtx := ctx
	if m.proxies != nil {
		proxyURLs, err := m.resolveProxyURLs(ctx, owners, proxyMap)
		if err != nil {
			return fmt.Errorf("resolve proxies: %w", err)
		}

		fetchCtx = netproxy.WithProxyURL(ctx, netproxy.PickRandom(proxyURLs))
	}

	err = m.publish(fetchCtx, p.URL, p.Format, path)
	if err == nil {
		if info.Size() > 0 {
			_ = lock.Truncate(0)
		}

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
	if ttl < 0 {
		return false, nil
	}

	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}

	if err != nil {
		return false, err
	}

	return ttl == 0 || time.Since(info.ModTime()) < ttl, nil
}

func (m *Mirror) resolveProxyURLs(ctx context.Context, owners []mihomo.RuleProvider, proxyMap map[entity.RuleProviderTarget][]string) ([]string, error) {
	seen := make(map[string]struct{})

	var out []string

	for _, owner := range owners {
		var (
			urls []string
			err  error
		)

		if proxyMap != nil {
			urls = proxyMap[entity.RuleProviderTarget{ConfigID: owner.ConfigID, Name: owner.Name}]
		} else {
			urls, err = m.proxies.EnabledURLsByRuleProvider(ctx, owner.ConfigID, owner.Name)
			if err != nil {
				return nil, err
			}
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
