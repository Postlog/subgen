package ruleset

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/postlog/subgen/internal/mihomo"
)

const downloadTimeout = 30 * time.Second

func (m *Mirror) download(ctx context.Context, p mihomo.RuleProvider) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.URL, nil)
	if err != nil {
		return nil, errors.New("invalid provider URL")
	}

	resp, err := m.hc.Do(req)
	if err != nil {
		// Avoid printing credentials in a provider URL in scheduler logs.
		var requestErr *url.Error
		if errors.As(err, &requestErr) {
			return nil, requestErr.Err
		}

		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("upstream status %d", resp.StatusCode)
	}

	const maxSize = 64 << 20

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxSize+1))
	if err != nil {
		return nil, fmt.Errorf("read upstream: %w", err)
	}

	if len(data) == 0 || len(data) > maxSize {
		return nil, errors.New("invalid mirror response size")
	}

	if !matchesFormat(data, p.Format) {
		return nil, fmt.Errorf("unexpected provider format (expected %s)", p.Format)
	}

	return data, nil
}
