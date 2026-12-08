// Package netproxy provides per-request outbound proxy routing on top of a single shared
// http.Transport. Callers attach a chosen proxy URL to the request context via
// WithProxyURL, and ProxyFunc resolves it in Transport.Proxy (falling back to
// http.ProxyFromEnvironment when unset). Because Go's http.Transport keys idle connection
// pools by (proxyURL, target), one transport safely serves dynamic proxy changes without
// leaking pools.
package netproxy

import (
	"context"
	"errors"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strings"
)

type ctxKey struct{}

// WithProxyURL returns a derived context carrying rawURL for ProxyFunc. An empty rawURL
// leaves the context unchanged so ProxyFunc falls back to environment variables.
func WithProxyURL(ctx context.Context, rawURL string) context.Context {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return ctx
	}

	return context.WithValue(ctx, ctxKey{}, rawURL)
}

// ProxyFunc is an http.Transport.Proxy callback that honors a per-request proxy URL
// attached with WithProxyURL and otherwise delegates to http.ProxyFromEnvironment.
func ProxyFunc(req *http.Request) (*url.URL, error) {
	if raw, ok := req.Context().Value(ctxKey{}).(string); ok && raw != "" {
		return url.Parse(raw)
	}

	return http.ProxyFromEnvironment(req)
}

// PickRandom selects one proxy URL uniformly at random from candidates, or returns ""
// when empty.
func PickRandom(candidates []string) string {
	switch len(candidates) {
	case 0:
		return ""
	case 1:
		return candidates[0]
	default:
		return candidates[rand.IntN(len(candidates))] //nolint:gosec // non-cryptographic load distribution across operator proxies
	}
}

// ValidateURL checks that raw is a supported outbound proxy URL (http, https, socks5,
// or socks5h) with a host (and explicit port for SOCKS5 schemes).
func ValidateURL(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return errors.New("proxy URL is required")
	}

	u, err := url.Parse(raw)
	if err != nil {
		return err
	}

	scheme := strings.ToLower(u.Scheme)
	switch scheme {
	case "http", "https":
		if u.Hostname() == "" {
			return errors.New("proxy host is required")
		}
	case "socks5", "socks5h":
		if u.Hostname() == "" || u.Port() == "" {
			return errors.New("socks5 proxy requires host and port")
		}
	default:
		return errors.New("unsupported proxy scheme")
	}

	return nil
}

// RedactURL masks any password in raw using url.URL.Redacted for safe display and logs.
func RedactURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return raw
	}

	return u.Redacted()
}
