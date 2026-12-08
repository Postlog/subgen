// Package netproxy provides per-request outbound proxy routing on top of a single shared
// http.Transport. Callers attach a chosen proxy URL to the request context via
// WithProxyURL, and ProxyFunc resolves it in Transport.Proxy (connecting directly when
// unset; process environment variables are not read). Because Go's http.Transport keys idle
// connection pools by (proxyURL, target), one transport safely serves dynamic proxy
// changes without leaking pools.
package netproxy

import (
	"context"
	"errors"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// Supported outbound proxy URL schemes.
const (
	SchemeHTTP    = "http"
	SchemeHTTPS   = "https"
	SchemeSOCKS5  = "socks5"
	SchemeSOCKS5H = "socks5h"
)

type ctxKey struct{}

// WithProxyURL returns a derived context carrying rawURL for ProxyFunc. An empty rawURL
// leaves the context unchanged so requests connect directly.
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
// attached with WithProxyURL and connects directly otherwise.
func ProxyFunc(req *http.Request) (*url.URL, error) {
	if raw := ProxyURLFromContext(req.Context()); raw != "" {
		return url.Parse(raw)
	}

	return nil, nil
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
// or socks5h) without control characters, path, query, or fragment, with a valid host
// and port (port 1-65535; required for SOCKS5 schemes).
func ValidateURL(raw string) error {
	if hasControlChar(raw) {
		return errors.New("proxy URL contains control characters")
	}

	raw = strings.TrimSpace(raw)
	if raw == "" {
		return errors.New("proxy URL is required")
	}

	u, err := url.Parse(raw)
	if err != nil {
		return err
	}

	if u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("proxy URL must not contain path, query, or fragment")
	}

	scheme := strings.ToLower(u.Scheme)
	switch scheme {
	case SchemeHTTP, SchemeHTTPS:
		if u.Hostname() == "" {
			return errors.New("proxy host is required")
		}
	case SchemeSOCKS5, SchemeSOCKS5H:
		if u.Hostname() == "" || u.Port() == "" {
			return errors.New("socks5 proxy requires host and port")
		}
	default:
		return errors.New("unsupported proxy scheme")
	}

	if portStr := u.Port(); portStr != "" {
		port, err := strconv.Atoi(portStr)
		if err != nil || port < 1 || port > 65535 {
			return errors.New("proxy port must be 1-65535")
		}
	}

	return nil
}

func hasControlChar(s string) bool {
	for i := range len(s) {
		if s[i] < 0x20 || s[i] == 0x7f {
			return true
		}
	}

	return false
}

// RedactURL masks any password in raw with bullet dots (user:•••••@host) for safe display
// and logs. Malformed inputs fail closed so unparsed credentials can never leak.
func RedactURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}

	u, err := url.Parse(trimmed)
	if err != nil {
		return redactMalformed(trimmed)
	}

	if u.User == nil {
		return u.String()
	}

	if _, hasPass := u.User.Password(); !hasPass {
		return u.String()
	}

	encodedUser := url.User(u.User.Username()).String()
	base := *u
	base.User = nil
	s := base.String()

	if prefix, rest, ok := strings.Cut(s, "://"); ok {
		return prefix + "://" + encodedUser + ":•••••@" + rest
	}

	return "[invalid proxy URL]"
}

func redactMalformed(raw string) string {
	prefix, rest, ok := strings.Cut(raw, "://")
	if !ok {
		return "[invalid proxy URL]"
	}

	if at := strings.LastIndex(rest, "@"); at >= 0 {
		return prefix + "://•••••@" + rest[at+1:]
	}

	return "[invalid proxy URL]"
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

// SameEndpoint reports whether two proxy URLs target the same scheme, host, and effective
// port (ignoring credentials). Used to prevent silently forwarding a saved password to a
// different destination when the URL changes.
func SameEndpoint(a, b string) bool {
	ua, errA := url.Parse(strings.TrimSpace(a))
	ub, errB := url.Parse(strings.TrimSpace(b))

	if errA != nil || errB != nil {
		return false
	}

	sa := strings.ToLower(ua.Scheme)

	sb := strings.ToLower(ub.Scheme)
	if sa != sb {
		return false
	}

	if !strings.EqualFold(ua.Hostname(), ub.Hostname()) {
		return false
	}

	return effectivePort(sa, ua.Port()) == effectivePort(sb, ub.Port())
}

func effectivePort(scheme, port string) string {
	if port != "" {
		return port
	}

	switch scheme {
	case SchemeHTTP:
		return "80"
	case SchemeHTTPS:
		return "443"
	default:
		return ""
	}
}
