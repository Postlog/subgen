package fleet

import (
	"context"
	"time"

	"github.com/postlog/subgen/internal/entity"
)

const (
	observationTTL           = 15 * time.Second
	partialObservationTTL    = 3 * time.Second
	clientInvalidateCooldown = 5 * time.Second
)

type observation struct {
	ready   chan struct{}
	fleet   *entity.Fleet
	err     error
	expires time.Time
}

// PanelFleet shares a recent observation or starts one poll for all waiting readers.
func (s *Service) PanelFleet(ctx context.Context) (*entity.Fleet, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.mu.Lock()

	o := s.observation
	if o == nil || (!o.expires.IsZero() && !time.Now().Before(o.expires)) {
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

// InvalidateObservations makes the next reader poll again. An older poll can no longer publish counters.
func (s *Service) InvalidateObservations() {
	s.mu.Lock()
	s.observation = nil
	s.mu.Unlock()
}

// InvalidateObservationsThrottled invalidates the observation cache for client-initiated
// refresh requests, enforcing a 5-second cooldown to prevent panel-poll amplification.
func (s *Service) InvalidateObservationsThrottled() bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	if !s.lastClientI.IsZero() && now.Sub(s.lastClientI) < clientInvalidateCooldown {
		return false
	}

	s.lastClientI = now
	s.observation = nil

	return true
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
			o.expires = time.Now().Add(partialObservationTTL)
		default:
			s.usage = usage
			o.expires = time.Now().Add(observationTTL)
		}
	}

	close(o.ready)
}
