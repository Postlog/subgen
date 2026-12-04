package xui

import (
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/postlog/subgen/internal/entity"
)

func TestClient_ClientBinding(t *testing.T) {
	t.Parallel()
	c, target := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/panel/api/clients/get/alice", r.URL.Path)

		_, _ = io.WriteString(w, `{"success":true,"obj":{"client":{"id":17,"uuid":"11111111-1111-4111-8111-111111111111","email":"alice","subId":"sub","flow":"vision"},"inboundIds":[4,5]}}`)
	})
	client, ids, err := c.ClientBinding(t.Context(), target, "alice")
	require.NoError(t, err)
	require.Equal(t, entity.PanelClient{Email: "alice", SubID: "sub", Flow: "vision", UUID: testClientID}, client)
	require.Equal(t, []int{4, 5}, ids)
}
