package xui

import (
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestClient_AttachClients(t *testing.T) {
	t.Parallel()
	c, target := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		require.Equal(t, "/panel/api/clients/bulkAttach", r.URL.Path)
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.JSONEq(t, `{"inboundIds":[9],"emails":["alice","bob"]}`, string(body))

		_, _ = io.WriteString(w, `{"success":true,"obj":{"attached":["alice"],"skipped":["bob"]}}`)
	})
	got, err := c.AttachClients(t.Context(), target, []string{"alice", "bob"}, 9)
	require.NoError(t, err)
	require.Equal(t, []string{"alice", "bob"}, got)
}
