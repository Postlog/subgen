package xui

import (
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/postlog/subgen/internal/entity"
)

func TestClient_CreateClients(t *testing.T) {
	t.Parallel()
	c, target := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/panel/api/clients/bulkCreate", r.URL.Path)

		_, _ = io.WriteString(w, `{"success":true,"obj":{"created":1,"skipped":[{"email":"bob","reason":"conflict"}]}}`)
	})
	got, err := c.CreateClients(t.Context(), target, []entity.ClientSpec{{Email: "alice"}, {Email: "bob"}}, 42)
	require.NoError(t, err)
	require.Equal(t, []string{"alice"}, got)
}
