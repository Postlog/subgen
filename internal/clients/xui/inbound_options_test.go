package xui

import (
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/postlog/subgen/internal/entity"
)

func TestClient_InboundOptions(t *testing.T) {
	t.Parallel()
	c, target := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/panel/api/inbounds/options", r.URL.Path)

		_, _ = io.WriteString(w, `{"success":true,"obj":[{"id":13,"port":443,"protocol":"vless"}]}`)
	})
	opts, err := c.InboundOptions(t.Context(), target)
	require.NoError(t, err)
	require.Equal(t, []entity.PanelInbound{{ID: 13, Port: 443, Protocol: "vless"}}, opts)
}
