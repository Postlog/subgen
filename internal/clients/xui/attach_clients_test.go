package xui

import (
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestClient_AttachClients(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name, reply string
		confirmed   []string
		err         string
	}{
		{"success.attached_and_present", `{"success":true,"obj":{"attached":["alice"],"skipped":["bob"]}}`, []string{"alice", "bob"}, ""},
		{"error.partial_success", `{"success":true,"obj":{"attached":["alice"],"errors":["bob: not found"]}}`, []string{"alice"}, "bob: not found"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c, target := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				require.Equal(t, http.MethodPost, r.Method)
				require.Equal(t, "/panel/api/clients/bulkAttach", r.URL.Path)
				body, err := io.ReadAll(r.Body)
				require.NoError(t, err)
				require.JSONEq(t, `{"inboundIds":[9],"emails":["alice","bob"]}`, string(body))

				_, _ = io.WriteString(w, tc.reply)
			})

			got, err := c.AttachClients(t.Context(), target, []string{"alice", "bob"}, 9)
			if tc.err != "" {
				require.EqualError(t, err, tc.err)
			} else {
				require.NoError(t, err)
			}

			require.Equal(t, tc.confirmed, got)
		})
	}
}
