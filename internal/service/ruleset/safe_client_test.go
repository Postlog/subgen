package ruleset

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/netproxy"
)

func TestIsPublicIP(t *testing.T) {
	t.Parallel()

	cases := []struct {
		ip   string
		want bool
	}{
		{"1.1.1.1", true},
		{"8.8.8.8", true},
		{"2606:4700:4700::1111", true},
		{"127.0.0.1", false},
		{"::1", false},
		{"10.0.0.1", false},
		{"172.16.0.1", false},
		{"192.168.1.1", false},
		{"169.254.169.254", false},
		{"100.64.0.1", false},
		{"0.0.0.0", false},
		{"224.0.0.1", false},
		{"::ffff:127.0.0.1", false},
		{"::ffff:169.254.169.254", false},
		{"fe80::1", false},
		{"fc00::1", false},
	}

	for _, tc := range cases {
		t.Run(tc.ip, func(t *testing.T) {
			t.Parallel()

			addr := netip.MustParseAddr(tc.ip)
			assert.Equal(t, tc.want, isPublicIP(addr))
		})
	}
}

func TestNewChecker_BlocksLoopbackAndPrivateIPs(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("example.com\n"))
	}))
	defer srv.Close()

	// Default production checker blocks loopback SSRF without connecting.
	res := NewChecker().Check(context.Background(), srv.URL, "text")
	assert.Equal(t, entity.RulesetCheckUnreachable, res.Outcome)
	assert.Contains(t, res.Detail, "public IP")

	// Metadata IP is also blocked before dialing.
	meta := NewChecker().Check(context.Background(), "http://169.254.169.254/latest/meta-data/", "text")
	assert.Equal(t, entity.RulesetCheckUnreachable, meta.Outcome)
	assert.Contains(t, meta.Detail, "public IP")

	// Embedded credentials are rejected.
	cred := NewChecker().Check(context.Background(), "https://user:pass@example.com/rules.txt", "text")
	assert.Equal(t, entity.RulesetCheckUnreachable, cred.Outcome)
}

func TestNewChecker_BlocksPrivateIPsAndLocalhostEvenWhenProxied(t *testing.T) {
	t.Parallel()

	proxiedCtx := netproxy.WithProxyURL(context.Background(), "http://127.0.0.1:1")

	for _, target := range []string{
		"http://127.0.0.1:8080/rules.txt",
		"http://169.254.169.254/latest/meta-data/",
		"http://[::1]:8080/rules.txt",
		"http://localhost/rules.txt",
		"http://sub.localhost/rules.txt",
	} {
		res := NewChecker().Check(proxiedCtx, target, "text")
		assert.Equal(t, entity.RulesetCheckUnreachable, res.Outcome, "target=%s", target)
		assert.Contains(t, res.Detail, "public IP", "target=%s", target)
	}
}
