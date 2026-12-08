package netproxy_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/postlog/subgen/internal/netproxy"
)

func TestValidateURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		raw     string
		wantErr bool
	}{
		{name: "success.socks5", raw: "socks5://172.18.0.1:10898"},
		{name: "success.socks5h_auth", raw: "socks5h://user:pass@127.0.0.1:1080"},
		{name: "success.http", raw: "http://proxy.internal:3128"},
		{name: "success.https_default_port", raw: "https://proxy.example.com"},
		{name: "error.empty", raw: "", wantErr: true},
		{name: "error.no_scheme", raw: "127.0.0.1:1080", wantErr: true},
		{name: "error.unsupported_scheme", raw: "ftp://127.0.0.1:21", wantErr: true},
		{name: "error.socks5_no_port", raw: "socks5://127.0.0.1", wantErr: true},
		{name: "error.http_no_host", raw: "http:///path", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := netproxy.ValidateURL(tc.raw)
			if tc.wantErr {
				require.Error(t, err)
				return
			}

			require.NoError(t, err)
		})
	}
}

func TestProxyFunc_ContextOverride(t *testing.T) {
	t.Parallel()

	ctx := netproxy.WithProxyURL(context.Background(), "socks5://172.18.0.1:10898")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://nl1.example:61001/panel/api/inbounds/list", nil)
	require.NoError(t, err)

	got, err := netproxy.ProxyFunc(req)
	require.NoError(t, err)
	require.NotNil(t, got)
	require.Equal(t, "socks5://172.18.0.1:10898", got.String())
}

func TestPickRandom(t *testing.T) {
	t.Parallel()

	require.Empty(t, netproxy.PickRandom(nil))
	require.Equal(t, "socks5://a:1", netproxy.PickRandom([]string{"socks5://a:1"}))

	candidates := []string{"socks5://a:1", "socks5://b:2"}
	seen := make(map[string]bool)

	for range 64 {
		picked := netproxy.PickRandom(candidates)
		require.Contains(t, candidates, picked)
		seen[picked] = true
	}

	require.Len(t, seen, 2)
}

func TestRedactURL(t *testing.T) {
	t.Parallel()

	require.Equal(t, "socks5://user:xxxxx@127.0.0.1:1080", netproxy.RedactURL("socks5://user:secret@127.0.0.1:1080"))
	require.Equal(t, "socks5://172.18.0.1:10898", netproxy.RedactURL("socks5://172.18.0.1:10898"))
}
