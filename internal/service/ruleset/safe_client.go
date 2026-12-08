package ruleset

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/postlog/subgen/internal/netproxy"
)

const (
	maxRedirects       = 3
	maxMRSMirrorBytes  = 128 << 20 // 128 MiB cap for binary .mrs geo/rule databases
	maxTextMirrorBytes = 32 << 20  // 32 MiB cap for text/yaml rule files
	maxYAMLCheckBytes  = 8 << 20   // 8 MiB RAM cap when parsing YAML probes
)

var (
	errSSRFBlocked      = errors.New("target address is not a public IP")
	errInvalidScheme    = errors.New("only http and https URLs are allowed")
	errRedirectInsecure = errors.New("redirect to non-https URL blocked")
	errTooManyRedirects = errors.New("too many redirects")
	errUserinfoBlocked  = errors.New("credentials in URL are not allowed")

	cgnatPrefix     = netip.MustParsePrefix("100.64.0.0/10")
	benchmarkPrefix = netip.MustParsePrefix("198.18.0.0/15")
	docV4Prefixes   = []netip.Prefix{
		netip.MustParsePrefix("192.0.2.0/24"),
		netip.MustParsePrefix("198.51.100.0/24"),
		netip.MustParsePrefix("203.0.113.0/24"),
	}
	docV6Prefix = netip.MustParsePrefix("2001:db8::/32")
)

// isPublicIP reports whether addr is a globally routable public unicast IP address.
// It rejects loopback, RFC1918/ULA private, link-local (including cloud metadata
// 169.254.169.254), CGNAT (100.64.0.0/10), multicast, unspecified, documentation,
// benchmark, and IPv4-mapped IPv6 encodings of any of the above.
func isPublicIP(addr netip.Addr) bool {
	if !addr.IsValid() {
		return false
	}

	addr = addr.Unmap()
	if !addr.IsGlobalUnicast() || addr.IsPrivate() || addr.IsLoopback() ||
		addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() ||
		addr.IsMulticast() || addr.IsUnspecified() || addr.IsInterfaceLocalMulticast() {
		return false
	}

	if addr.Is4() {
		if cgnatPrefix.Contains(addr) || benchmarkPrefix.Contains(addr) {
			return false
		}

		for _, p := range docV4Prefixes {
			if p.Contains(addr) {
				return false
			}
		}

		return true
	}

	return !docV6Prefix.Contains(addr)
}

// safeDialContext resolves host at connect time, verifies every resolved IP is globally
// routable (defeating DNS rebinding and internal SSRF), and dials the validated IP directly.
func safeDialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, fmt.Errorf("invalid address: %w", err)
	}

	var ips []netip.Addr

	if parsed, err := netip.ParseAddr(host); err == nil {
		ips = []netip.Addr{parsed}
	} else {
		addrs, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		if err != nil {
			return nil, fmt.Errorf("dns lookup failed: %w", err)
		}

		if len(addrs) == 0 {
			return nil, errors.New("dns lookup returned no addresses")
		}

		ips = addrs
	}

	for _, ip := range ips {
		if !isPublicIP(ip) {
			return nil, errSSRFBlocked
		}
	}

	dialer := &net.Dialer{Timeout: 10 * time.Second}

	var lastErr error

	for _, ip := range ips {
		conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.Unmap().String(), port))
		if err == nil {
			return conn, nil
		}

		lastErr = err
	}

	return nil, lastErr
}

// safeDialOrProxy allows dialing an operator-configured outbound proxy (which may live on
// loopback or a private network such as a Docker host bridge), while enforcing public-IP-only
// SSRF protection on all direct connections.
func safeDialOrProxy(ctx context.Context, network, address string) (net.Conn, error) {
	if netproxy.ProxyURLFromContext(ctx) != "" {
		dialer := &net.Dialer{Timeout: 10 * time.Second}
		return dialer.DialContext(ctx, network, address)
	}

	return safeDialContext(ctx, network, address)
}

// safeTargetTransport enforces literal non-public IP and localhost blocking on every
// outbound request (including redirects), even when routed through an operator proxy
// where dial-time checks only see the proxy address itself.
type safeTargetTransport struct {
	base http.RoundTripper
}

func (t safeTargetTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL != nil {
		if err := validateSafeTargetHost(req.URL.Hostname()); err != nil {
			return nil, err
		}
	}

	return t.base.RoundTrip(req)
}

func validateSafeTargetHost(host string) error {
	h := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	if h == "" {
		return errors.New("invalid URL")
	}

	if h == "localhost" || strings.HasSuffix(h, ".localhost") {
		return errSSRFBlocked
	}

	if ip, err := netip.ParseAddr(h); err == nil && !isPublicIP(ip) {
		return errSSRFBlocked
	}

	return nil
}

// NewSafeHTTPClient builds an HTTP client that blocks all non-public IPs at dial time
// (when connecting directly), blocks literal private/loopback/metadata IPs and localhost
// even when proxied, and restricts redirects to at most 3 HTTPS hops without embedded
// credentials. Per-request operator proxies attached via netproxy.WithProxyURL are honored.
func NewSafeHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects {
				return errTooManyRedirects
			}

			if req.URL == nil || !strings.EqualFold(req.URL.Scheme, "https") {
				return errRedirectInsecure
			}

			if req.URL.User != nil {
				return errUserinfoBlocked
			}

			return nil
		},
		Transport: safeTargetTransport{
			base: &http.Transport{
				Proxy:           netproxy.ProxyFunc,
				TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12},
				DialContext:     safeDialOrProxy,
			},
		},
	}
}

// NewUnsafeHTTPClient builds an HTTP client without private-IP blocking. Intended solely
// for local loopback tests (unit tests and apitest with SUBGEN_ALLOW_PRIVATE_RULESETS=true).
func NewUnsafeHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			Proxy:           netproxy.ProxyFunc,
			TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12},
		},
	}
}

func validateTargetURL(raw string) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return errors.New("empty URL")
	}

	u, err := url.Parse(trimmed)
	if err != nil || u.Host == "" || u.Hostname() == "" {
		return errors.New("invalid URL")
	}

	if u.User != nil {
		return errUserinfoBlocked
	}

	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return errInvalidScheme
	}

	return nil
}

func maxBytesForFormat(format string) int64 {
	if strings.EqualFold(format, "mrs") {
		return maxMRSMirrorBytes
	}

	return maxTextMirrorBytes
}
