// Package ruleset mirrors upstream rule-provider files so clients fetch them from
// subgen (over the RU1 TLS endpoint) instead of GitHub, which can be unreachable
// from RU networks. It is the service layer for rule mirroring.
package ruleset

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/postlog/subgen/internal/mihomo"
)

// An entry belongs to an upstream URL. Its gate coalesces concurrent refreshes.
type entry struct {
	gate       chan struct{}
	data       []byte
	fetched    time.Time
	retryAfter time.Time
	lastError  error
}

type Mirror struct {
	hc      *http.Client
	routing routingRepo
	mu      sync.Mutex
	entries map[string]*entry
}

func New(routing routingRepo) *Mirror {
	return &Mirror{
		hc: &http.Client{
			Timeout:   30 * time.Second,
			Transport: &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}},
		},
		routing: routing,
		entries: make(map[string]*entry),
	}
}

// Get resolves the current config before serving data, including cache hits.
// A nil body means that the catalog has no matching mirror.
func (m *Mirror) Get(ctx context.Context, file string, configID int64) ([]byte, error) {
	e, p, err := m.lookup(ctx, file, configID)
	if err != nil || e == nil {
		return nil, err
	}

	select {
	case e.gate <- struct{}{}:
		defer func() { <-e.gate }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	ttl := 24 * time.Hour
	if p.MirrorInterval > 0 {
		ttl = time.Duration(p.MirrorInterval) * time.Second
	}

	if e.data != nil && time.Since(e.fetched) < ttl {
		return e.data, nil
	}

	if time.Now().Before(e.retryAfter) {
		return e.data, e.lastError
	}

	data, err := m.download(ctx, p.URL)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}

		e.retryAfter = time.Now().Add(min(ttl, 5*time.Second))
		if e.data != nil {
			return e.data, nil
		}

		e.lastError = err

		return nil, err
	}

	e.data = data
	e.fetched = time.Now()
	e.retryAfter = time.Time{}
	e.lastError = nil

	return data, nil
}

// Serialize catalog reads with cache reconciliation so a slower lookup cannot reinsert
// a deleted source. Downloads only hold their own entry's gate.
func (m *Mirror) lookup(ctx context.Context, file string, configID int64) (*entry, mihomo.RuleProvider, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	providers, err := m.routing.MirroredProviders(ctx)
	if err != nil {
		return nil, mihomo.RuleProvider{}, fmt.Errorf("routing.MirroredProviders: %w", err)
	}

	active := make(map[string]bool, len(providers))

	var selected *mihomo.RuleProvider

	for i := range providers {
		p := &providers[i]

		active[p.URL] = true
		if selected == nil && p.File() == file && (configID == 0 || p.ConfigID == configID) {
			selected = p
		}
	}

	for url := range m.entries {
		if !active[url] {
			delete(m.entries, url)
		}
	}

	if selected == nil {
		return nil, mihomo.RuleProvider{}, nil
	}

	e := m.entries[selected.URL]
	if e == nil {
		e = &entry{gate: make(chan struct{}, 1)}
		m.entries[selected.URL] = e
	}

	return e, *selected, nil
}

func (m *Mirror) download(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}

	resp, err := m.hc.Do(req)
	if err != nil {
		return nil, err
	}

	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}

	const maxSize = 64 << 20

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxSize+1))
	if err != nil {
		return nil, fmt.Errorf("io.ReadAll: %w", err)
	}

	if len(body) == 0 || len(body) > maxSize {
		return nil, errors.New("invalid mirror response size")
	}

	return body, nil
}
