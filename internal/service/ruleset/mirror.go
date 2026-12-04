// Package ruleset checks and mirrors upstream Mihomo rule providers.
package ruleset

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/postlog/subgen/internal/mihomo"
)

type Mirror struct {
	hc      *http.Client
	routing routingRepo
	dir     string
}

func New(routing routingRepo, dir string) *Mirror {
	return &Mirror{
		hc: &http.Client{Timeout: downloadTimeout, Transport: &http.Transport{
			TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12},
		}},
		routing: routing,
		dir:     dir,
	}
}

func (m *Mirror) path(p mihomo.RuleProvider) string {
	key := sha256.Sum256([]byte(p.URL + "\x00" + strings.ToLower(p.Format)))
	return filepath.Join(m.dir, fmt.Sprintf("%x.rules", key))
}

// Get resolves the live mapping and streams the last publication. A nil reader
// means the file is absent from the catalog. The caller owns the returned reader.
func (m *Mirror) Get(ctx context.Context, file string, configID int64) (io.ReadCloser, error) {
	providers, err := m.routing.MirroredProviders(ctx)
	if err != nil {
		return nil, fmt.Errorf("list mirrored providers: %w", err)
	}

	for _, p := range providers {
		if p.File() != file || (configID != 0 && p.ConfigID != configID) {
			continue
		}

		path := m.path(p)

		f, err := os.Open(path) //nolint:gosec // name is a local content-source digest
		if err == nil {
			return f, nil
		}

		if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}

		if err := m.update(ctx, p, path, 0); err != nil {
			return nil, err
		}

		f, err = os.Open(path) //nolint:gosec // same local digest
		if err != nil {
			return nil, err
		}

		return f, nil
	}

	return nil, nil
}
