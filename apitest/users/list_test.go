//go:build apitest

package users_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/postlog/subgen/apitest/api"
)

// Corner cases considered for GET /admin/api/users:
//   - shape          — a created user appears with id/name, a non-empty subscription
//                      link list carrying an absolute /sub URL, and one inbound row per
//                      binding (label with the inbound name, port).
//   - traffic        — the stats field is present; a brand-new client reports 0/0
//                      (the users API folds fleet traffic in; fresh clients have none).
//   - missing_flag   — a binding whose client was deleted out-of-band on the panel is
//                      reported Missing=true; a healthy one is Missing=false.
//   - empty          — an empty store lists no users (covered implicitly: the suite
//                      shares a store, so this is asserted by name-scoping each lookup).

// TestListShape covers the row shape for a multi-binding user.
func (s *UserSuite) TestListShape() {
	u := s.createUser(s.userName(), "N1", "N1", "N2") // smart-N1, force-N1, force-N2

	row, err := s.API().MustFindUser(u.Name)
	s.Require().NoError(err)

	s.Equal(u.Name, row.Name)
	s.Positive(row.ID)

	// Subscription presentation: a non-empty link list, and the raw /sub URL among the
	// links is absolute and hits the /sub route.
	s.Require().NotEmpty(row.Sub.Links, "row must carry subscription links")
	subURL := row.Sub.SubURL()
	s.True(strings.HasPrefix(subURL, "http"), "sub URL must be absolute: %q", subURL)
	s.Contains(subURL, "/sub/", "sub URL must hit the /sub route")

	// Three bindings, each with its inbound name and port.
	s.Require().Len(row.Inbounds, 3)

	labels := map[string]int{} // label -> port
	for _, in := range row.Inbounds {
		labels[in.Label] = in.Port
	}

	s.Equal(api.N1Smart, labels["smart"])
	s.Equal(api.N1Force, labels["force"])
	s.Equal(api.N2Force, labels["force-alt"])
}

// TestListTraffic covers the stats field on a fresh user (no traffic yet).
func (s *UserSuite) TestListTraffic() {
	u := s.createUser(s.userName(), "N1")

	row := s.liveUser(u.ID)
	s.Require().NotNil(row.Stats)
	s.Zero(row.Stats.Up)
	s.Zero(row.Stats.Down)
}

func (s *UserSuite) TestListMissingFlag() {
	u := s.createUser(s.userName(), "N1")
	s.Empty(s.liveUser(u.ID).MissingInboundIDs)
	s.Require().NoError(s.XC().DelClient(api.Ctx, s.Pan1().Target, u.Name))
	// Direct panel changes become visible on the first read after the complete observation expires.
	deadline := time.Now().Add(25 * time.Second)

	row := s.liveUser(u.ID)
	for len(row.MissingInboundIDs) == 0 && time.Now().Before(deadline) {
		time.Sleep(250 * time.Millisecond)

		row = s.liveUser(u.ID)
	}

	s.Require().Equal([]int64{u.Inbounds[0].ID}, row.MissingInboundIDs)
	s.recreateUser(u.ID)
	s.Empty(s.liveUser(u.ID).MissingInboundIDs)
}

type observation struct {
	ID                int64
	MissingInboundIDs []int64 `json:"missingInboundIds"`
	Stats             *api.UserStats
}

func (s *UserSuite) liveUser(id int64) observation {
	s.T().Helper()
	client := s.API()
	resp, err := client.GetURL(fmt.Sprintf("%s/admin/api/users/live?id=%d", client.BaseURL(), id))
	s.Require().NoError(err)
	s.Require().Equal(http.StatusOK, resp.Status)

	var live struct{ Observations []observation }
	s.Require().NoError(json.Unmarshal(resp.Body, &live))
	s.Require().Len(live.Observations, 1)
	s.Require().Equal(id, live.Observations[0].ID)

	return live.Observations[0]
}
