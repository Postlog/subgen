package xui

import (
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestClient_AttachClient(t *testing.T) {
	t.Parallel()
	c, target := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		require.Equal(t, "/panel/api/clients/test%2Fname/attach", r.URL.EscapedPath())
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.JSONEq(t, `{"inboundIds":[4]}`, string(body))

		_, _ = io.WriteString(w, `{"success":true}`)
	})
	require.NoError(t, c.AttachClient(t.Context(), target, "test/name", 4))
}
