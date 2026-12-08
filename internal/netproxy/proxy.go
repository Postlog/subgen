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

// ProxyURLFromContext returns the per-request proxy URL attached via WithProxyURL, or "".
func ProxyURLFromContext(ctx context.Context) string {
	if raw, ok := ctx.Value(ctxKey{}).(string); ok {
		return raw
	}

	return ""
}

// ProxyFunc is an http.Transport.Proxy callback that honors a per-request proxy URL
// attached with WithProxyURL and otherwise delegates to http.ProxyFromEnvironment.
func ProxyFunc(req *http.Request) (*url.URL, error) {
	if raw := ProxyURLFromContext(req.Context()); raw != "" {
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

// RedactURL masks any password in raw with bullet dots (user:•••••@host) for safe display
// and logs.
func RedactURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return raw
	}

	if u.User == nil {
		return u.String()
	}

	user := u.User.Username()
	if _, hasPass := u.User.Password(); !hasPass {
		return u.String()
	}

	base := *u
	base.User = nil
	s := base.String()

	if prefix, rest, ok := strings.Cut(s, "://"); ok {
		return prefix + "://" + user + ":•••••@" + rest
	}

	return u.Redacted()
}

// SplitURL strips embedded userinfo from raw and returns the bare URL alongside the
// decoded username and password.
func SplitURL(raw string) (baseURL, username, password string) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", "", ""
	}

	u, err := url.Parse(trimmed)
	if err != nil {
		return trimmed, "", ""
	}

	if u.User != nil {
		username = u.User.Username()
		password, _ = u.User.Password()
		u.User = nil
	}

	return u.String(), username, password
}

// ComposeURL combines rawURL with optional username/password credentials. When both
// username and password are empty, rawURL is returned trimmed as-is (preserving any
// credentials already embedded in rawURL). Otherwise, username/password set u.User.
func ComposeURL(rawURL, username, password string) (string, error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return "", nil
	}

	if username == "" && password == "" {
		return trimmed, nil
	}

	u, err := url.Parse(trimmed)
	if err != nil {
		return "", err
	}

	if password != "" {
		u.User = url.UserPassword(username, password)
	} else {
		u.User = url.User(username)
	}

	return u.String(), nil
}

// HasPassword reports whether raw embeds a non-empty password in its userinfo.
func HasPassword(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.User == nil {
		return false
	}

	pass, ok := u.User.Password()

	return ok && pass != ""
}
