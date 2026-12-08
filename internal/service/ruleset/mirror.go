// Package ruleset checks and mirrors upstream Mihomo rule providers.
package ruleset

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/postlog/subgen/internal/mihomo"
)

type mirrorKey struct {
	configID int64
	file     string
}

type Mirror struct {
	hc         *http.Client
	routing    routingRepo
	proxies    proxyResolver
	dir        string
	refreshSem chan struct{}

	catalogMu sync.Mutex
	revision  int64
	catalog   map[mirrorKey]mihomo.RuleProvider
}

// New builds a Mirror using the SSRF-hardened production HTTP client (blocks non-public IPs
// on direct fetches while honoring per-request operator proxies).
func New(routing routingRepo, proxies proxyResolver, dir string) *Mirror {
	return NewWithClient(routing, proxies, dir, NewSafeHTTPClient(downloadTimeout))
}

// NewWithClient builds a Mirror with a caller-supplied HTTP client (for tests or
// explicitly permitted private-network environments).
func NewWithClient(routing routingRepo, proxies proxyResolver, dir string, hc *http.Client) *Mirror {
	if hc == nil {
		hc = NewSafeHTTPClient(downloadTimeout)
	}

	return &Mirror{
		hc:         hc,
		routing:    routing,
		proxies:    proxies,
		dir:        dir,
		refreshSem: make(chan struct{}, 2),
	}
}

func (m *Mirror) path(p mihomo.RuleProvider) string {
	key := sha256.Sum256([]byte(p.URL + "\x00" + strings.ToLower(p.Format)))
	return filepath.Join(m.dir, fmt.Sprintf("%x.rules", key))
}

// Get resolves the live mapping and streams the last publication. A nil reader
// means the file is absent from the catalog. The caller owns the returned reader.
func (m *Mirror) Get(ctx context.Context, file string, configID int64) (io.ReadCloser, error) {
	p, ok, err := m.lookup(ctx, mirrorKey{configID: configID, file: file})
	if err != nil || !ok {
		return nil, err
	}

	path := m.path(p)

	f, err := os.Open(path) //nolint:gosec // name is a local content-source digest
	if err == nil {
		return f, nil
	}

	if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}

	if err := m.update(ctx, p, []mihomo.RuleProvider{p}, path, 0); err != nil {
		return nil, err
	}

	f, err = os.Open(path) //nolint:gosec // same local digest
	if err != nil {
		return nil, err
	}

	return f, nil
}

// lookup reads a single revision on warm requests. Only committed catalog
// changes require loading the provider list again.
func (m *Mirror) lookup(ctx context.Context, key mirrorKey) (mihomo.RuleProvider, bool, error) {
	revision, err := m.routing.MirrorRevision(ctx)
	if err != nil {
		return mihomo.RuleProvider{}, false, fmt.Errorf("read mirror catalog revision: %w", err)
	}

	m.catalogMu.Lock()
	defer m.catalogMu.Unlock()

	if m.catalog == nil || revision > m.revision {
		providers, err := m.routing.MirroredProviders(ctx)
		if err != nil {
			return mihomo.RuleProvider{}, false, fmt.Errorf("list mirrored providers: %w", err)
		}

		catalog := make(map[mirrorKey]mihomo.RuleProvider, 2*len(providers))
		for _, p := range providers {
			file := p.File()
			catalog[mirrorKey{configID: p.ConfigID, file: file}] = p

			legacy := mirrorKey{file: file}
			if _, exists := catalog[legacy]; !exists {
				catalog[legacy] = p
			}
		}

		m.catalog, m.revision = catalog, revision
	}

	p, ok := m.catalog[key]

	return p, ok, nil
}
