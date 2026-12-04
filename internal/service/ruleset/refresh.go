package ruleset

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/mihomo"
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
		ttl      time.Duration
	}

	sources := make(map[string]source, len(providers))
	for _, p := range providers {
		ttl := defaultTTL
		if p.MirrorInterval > 0 {
			ttl = time.Duration(p.MirrorInterval) * time.Second
		}

		path := m.path(p)
		if current, ok := sources[path]; !ok || ttl < current.ttl {
			sources[path] = source{provider: p, ttl: ttl}
		}
	}

	var failures []error

	for path, s := range sources {
		if err := ctx.Err(); err != nil {
			return err
		}

		if err := m.update(ctx, s.provider, path, s.ttl); err != nil {
			failures = append(failures, fmt.Errorf("refresh %s: %w", s.provider.File(), err))
		}
	}

	return errors.Join(failures...)
}

// ttl == 0 is a cold API read: any existing copy satisfies it, even if stale.
func (m *Mirror) update(ctx context.Context, p mihomo.RuleProvider, path string, ttl time.Duration) error {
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

	data, err := m.download(ctx, p)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		if _, writeErr := lock.WriteAt([]byte{1}, 0); writeErr != nil {
			return errors.Join(err, writeErr)
		}

		return fmt.Errorf("%w: %w", entity.ErrMirrorUnavailable, err)
	}

	// A fixed staging name is safe under the source lock. After a crash the next
	// successful download overwrites it before publishing.
	if err := os.WriteFile(path+".part", data, 0o600); err != nil {
		return err
	}

	return os.Rename(path+".part", path)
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
