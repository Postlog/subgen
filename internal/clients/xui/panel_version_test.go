package xui

import (
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestClient_PanelVersion(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct{ name, reply, want, err string }{
		{"success.installed", `{"success":true,"obj":{"panelVersion":"v3.1.0","xray":{"version":"other"}}}`, "v3.1.0", ""},
		{"empty.legacy", `{"success":true,"obj":{}}`, "", ""},
		{"error.unready", `{"success":true,"obj":null}`, "", "panel status unavailable"},
		{"error.panel", `{"success":false,"msg":"denied"}`, "", "denied"},
		{"error.malformed", `{`, "", "unexpected end"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c, target := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				require.Equal(t, http.MethodGet, r.Method)
				require.Equal(t, "/panel/api/server/status", r.URL.Path)
				require.Equal(t, "Bearer tok", r.Header.Get("Authorization"))

				_, _ = io.WriteString(w, tc.reply)
			})

			got, err := c.PanelVersion(t.Context(), target)
			if tc.err != "" {
				require.ErrorContains(t, err, tc.err)
				return
			}

			require.NoError(t, err)
			require.Equal(t, tc.want, got)
		})
	}
}
