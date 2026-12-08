package xui

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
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

func TestNew_ProxySupport(t *testing.T) {
	t.Parallel()

	c := New()
	tr, ok := c.hc.Transport.(*http.Transport)
	require.True(t, ok)
	require.NotNil(t, tr.Proxy)
	assert.Equal(t,
		reflect.ValueOf(http.ProxyFromEnvironment).Pointer(),
		reflect.ValueOf(tr.Proxy).Pointer(),
	)

	var proxyHits, directHits atomic.Int32

	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxyHits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true,"obj":[]}`))
	}))
	t.Cleanup(proxySrv.Close)

	directSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		directHits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true,"obj":[]}`))
	}))
	t.Cleanup(directSrv.Close)

	proxyURL, err := url.Parse(proxySrv.URL)
	require.NoError(t, err)

	tr.Proxy = func(req *http.Request) (*url.URL, error) {
		if req.URL.Hostname() == "nl1.panel.invalid" {
			return proxyURL, nil
		}

		return nil, nil
	}

	got, err := c.ListInbounds(t.Context(), entity.PanelTarget{
		BaseURL:  "http://nl1.panel.invalid:61001",
		BasePath: "/secret/",
		Token:    "tok",
	})
	require.NoError(t, err)
	assert.Empty(t, got)
	assert.Equal(t, int32(1), proxyHits.Load())
	assert.Equal(t, int32(0), directHits.Load())

	got, err = c.ListInbounds(t.Context(), entity.PanelTarget{
		BaseURL:  directSrv.URL,
		BasePath: "/secret/",
		Token:    "tok",
	})
	require.NoError(t, err)
	assert.Empty(t, got)
	assert.Equal(t, int32(1), proxyHits.Load())
	assert.Equal(t, int32(1), directHits.Load())
}
