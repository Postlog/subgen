package fleet

import (
	"context"
	"time"

	"github.com/postlog/subgen/internal/entity"
)

const observationTTL = 15 * time.Second

type observation struct {
	ready   chan struct{}
	fleet   *entity.Fleet
	err     error
	expires time.Time
}

// PanelFleet coalesces overlapping reads. Explicit callers can bypass a completed observation.
func (s *Service) PanelFleet(ctx context.Context, allowCached bool) (*entity.Fleet, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.mu.Lock()

	o := s.observation
	if o == nil || (!o.expires.IsZero() && (!allowCached || !time.Now().Before(o.expires))) {
		o = &observation{ready: make(chan struct{})}
		s.observation = o
		// Navigating away cancels one waiter. Other readers still need the same observation.
		go s.observe(context.WithoutCancel(ctx), o)
	}
	s.mu.Unlock()

	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-o.ready:
		return o.fleet, o.err
	}
}

// InvalidateObservations detaches any in-flight read before a subsequent admin request.
func (s *Service) InvalidateObservations() {
	s.mu.Lock()
	s.observation = nil
	s.mu.Unlock()
}

func (s *Service) observe(parent context.Context, o *observation) {
	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	defer cancel()

	f, _, err := s.panels(ctx, trafficAndPresence)

	var usage map[string]usageCounters
	if err == nil && len(f.UnreachableNodes) == 0 {
		usage = make(map[string]usageCounters, len(f.Subs))
		for id, sub := range f.Subs {
			usage[id] = usageCounters{sub.Up, sub.Down, sub.Total, sub.Expiry}
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	o.fleet, o.err = f, err
	if s.observation == o {
		switch {
		case err != nil:
			s.observation = nil
		case usage == nil:
			o.expires = time.Now().Add(3 * time.Second)
		default:
			s.usage = usage
			o.expires = time.Now().Add(observationTTL)
		}
	}

	close(o.ready)
}
