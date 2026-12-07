//go:build apitest

package sub_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/postlog/subgen/apitest/api"
)

func (s *SubPanelSuite) TestSubscriptionClients() {
	create := func() api.User {
		name := s.UniqueName("clients")
		result, err := s.API().CreateUser(name, []int64{s.InboundID("N1", "smart")})
		s.Require().NoError(err)
		s.Require().True(result.OK, result.Message())
		u, err := s.API().MustFindUser(name)
		s.Require().NoError(err)
		s.T().Cleanup(func() { _, _ = s.API().DeleteUser(u.ID) })

		return *u
	}

	alice, bob := create(), create()
	path := func(id int64) string { return fmt.Sprintf("/admin/api/users/%d/subscription-clients", id) }

	type observation struct {
		UserAgent string
		Label     string
		Platform  string
		Hwid      string
		Personal  bool
		Revision  int64
		Current   bool
		FetchedAt int64
	}

	type history struct {
		Personal bool
		Revision int64
		Clients  []observation
	}

	read := func(id int64) history {
		res, err := s.API().Get(path(id))
		s.Require().NoError(err)
		s.Require().Equal(http.StatusOK, res.Status)

		var h history
		s.Require().NoError(json.Unmarshal(res.Body, &h))
		s.Require().NotNil(h.Clients)

		return h
	}
	pending := func(u api.User) bool {
		res, err := s.API().Get("/admin/api/users?pendingUpdate=true&q=" + u.Name)
		s.Require().NoError(err)
		s.Require().Equal(http.StatusOK, res.Status)

		var page struct{ Users []api.User }
		s.Require().NoError(json.Unmarshal(res.Body, &page))

		for _, row := range page.Users {
			if row.ID == u.ID {
				return true
			}
		}

		return false
	}
	save := func(title string) {
		result, err := s.API().SaveConfig(api.Config{ProfileTitle: title})
		s.Require().NoError(err)
		s.Require().True(result.OK, result.Message())
	}

	unauth, err := api.New(s.API().BaseURL()).Get(path(alice.ID))
	s.Require().NoError(err)
	s.Equal(http.StatusUnauthorized, unauth.Status)
	missing, err := s.API().Get(path(-1))
	s.Require().NoError(err)
	s.Equal(http.StatusNotFound, missing.Status)

	save("Initial")

	initial := read(alice.ID)
	s.Require().Empty(initial.Clients)
	s.True(pending(alice))

	const ua = "ClashMi/1.2 platform/ios ClashMeta/1.19; mihomo/1.19"

	fetch := func(agent, hwid string) {
		req, err := http.NewRequestWithContext(s.T().Context(), http.MethodGet, alice.Sub.SubURL(), nil)
		s.Require().NoError(err)
		req.Header.Set("User-Agent", agent)

		if hwid != "" {
			req.Header.Set("X-HWID", hwid)
		}

		res, err := http.DefaultClient.Do(req)
		s.Require().NoError(err)
		s.Require().NoError(res.Body.Close())
		s.Require().Equal(http.StatusOK, res.StatusCode)
	}

	for _, headers := range [][2]string{{ua, "abc"}, {ua, "abc"}, {ua, "xyz"}, {"", "xyz"}, {"custom agent", ""}, {"", ""}} {
		fetch(headers[0], headers[1])
	}

	h := read(alice.ID)
	s.Require().Len(h.Clients, 5)
	s.Empty(read(bob.ID).Clients)
	s.False(pending(alice))
	s.True(pending(bob))

	for _, c := range h.Clients {
		s.True(c.Current)
		s.Equal(initial.Revision, c.Revision)
		s.WithinDuration(time.Now(), time.UnixMilli(c.FetchedAt), time.Minute)
	}

	s.Equal(observation{UserAgent: ua, Label: "Clash Mi 1.2", Platform: "iOS", Hwid: "abc", Current: true, Revision: h.Revision, FetchedAt: h.Clients[2].FetchedAt}, h.Clients[2])
	save("Initial")
	s.Equal(initial.Revision, read(alice.ID).Revision)
	save("Updated")
	s.True(pending(alice))
	fetch(ua, "abc")

	h = read(alice.ID)
	s.Equal(initial.Revision+1, h.Revision)
	s.True(h.Clients[2].Current)
	s.False(h.Clients[3].Current)
	s.True(pending(alice))

	custom := func(action string) {
		res, err := s.API().PostRaw("/admin/api/config/mihomo/custom/"+action, "application/json", []byte(fmt.Sprintf(`{"userId":%d}`, alice.ID)))
		s.Require().NoError(err)
		s.Require().Equal(http.StatusOK, res.Status, string(res.Body))
	}
	custom("create")
	fetch(ua, "abc")

	h = read(alice.ID)
	s.True(h.Personal)
	s.True(h.Clients[2].Personal)
	save("Base only")
	s.True(read(alice.ID).Clients[2].Current)
	custom("delete")

	h = read(alice.ID)
	s.False(h.Personal)
	s.False(h.Clients[2].Current)
}
