package xui

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/postlog/subgen/internal/entity"
)

// newTestClient spins up an httptest server running h and returns a Client plus a
// PanelTarget pointed at it. Server cleanup is registered on t.
func newTestClient(t *testing.T, h http.HandlerFunc) (*Client, entity.PanelTarget) {
	t.Helper()

	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)

	return New(), entity.PanelTarget{BaseURL: srv.URL, Token: "tok"}
}

func TestClient_PerRequestProxySelection(t *testing.T) {
	t.Parallel()

	var hitsA, hitsB atomic.Int32

	makeProxy := func(counter *atomic.Int32) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			counter.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"success":true,"obj":[]}`))
		}))
	}

	proxyA := makeProxy(&hitsA)
	defer proxyA.Close()

	proxyB := makeProxy(&hitsB)
	defer proxyB.Close()

	c := New()
	target := entity.PanelTarget{
		BaseURL:   "http://nl1.panel.invalid:61001",
		BasePath:  "/secret/",
		Token:     "tok",
		ProxyURLs: []string{proxyA.URL, proxyB.URL},
	}

	for range 32 {
		got, err := c.ListInbounds(context.Background(), target)
		require.NoError(t, err)
		require.Empty(t, got)
	}

	require.Greater(t, hitsA.Load(), int32(0), "expected first proxy to be chosen at least once")
	require.Greater(t, hitsB.Load(), int32(0), "expected second proxy to be chosen at least once")
	require.Equal(t, int32(32), hitsA.Load()+hitsB.Load())
}
