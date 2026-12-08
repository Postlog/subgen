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
		UserAgent      string
		Label          string
		Platform       string
		Hwid           string
		Personal       bool
		Revision       int64
		Current        bool
		ContentChanged bool
		FetchedAt      int64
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
	checkCounts := func(user api.User, current, total int) {
		u, err := s.API().MustFindUser(user.Name)
		s.Require().NoError(err)
		s.Equal(current, u.Sub.CurrentClients)
		s.Equal(total, u.Sub.ObservedClients)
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
	checkCounts(alice, 0, 0)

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
	checkCounts(alice, 5, 5)
	checkCounts(bob, 0, 0)

	for _, c := range h.Clients {
		s.True(c.Current)
		s.Equal(initial.Revision, c.Revision)
		s.WithinDuration(time.Now(), time.UnixMilli(c.FetchedAt), time.Minute)
	}

	s.Equal(observation{UserAgent: ua, Label: "Clash Mi 1.2", Platform: "iOS", Hwid: "abc", Current: true, Revision: h.Revision, FetchedAt: h.Clients[2].FetchedAt}, h.Clients[2])
	save("Initial")
	s.Equal(initial.Revision, read(alice.ID).Revision)
	save("Updated")
	checkCounts(alice, 0, 5)
	fetch(ua, "abc")

	h = read(alice.ID)
	s.Equal(initial.Revision+1, h.Revision)
	s.True(h.Clients[2].Current)
	s.False(h.Clients[3].Current)
	checkCounts(alice, 1, 5)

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

	recordPath := path(alice.ID) + "/delete"
	clearPath := path(alice.ID) + "/clear"

	guest := api.New(s.API().BaseURL())
	for _, endpoint := range []string{recordPath, clearPath} {
		res, err := guest.PostRaw(endpoint, "application/json", []byte(`{"userAgent":"","hwid":""}`))
		s.Require().NoError(err)
		s.Equal(http.StatusUnauthorized, res.Status)
	}

	post := func(endpoint, body string, status int) {
		res, err := s.API().PostRaw(endpoint, "application/json", []byte(body))
		s.Require().NoError(err)
		s.Require().Equal(status, res.Status, string(res.Body))
	}
	post(recordPath, `{"userAgent":""}`, http.StatusBadRequest)
	s.Require().Len(read(alice.ID).Clients, 5)
	post(recordPath, `{"userAgent":"","hwid":""}`, http.StatusOK)
	post(recordPath, `{"userAgent":"","hwid":""}`, http.StatusOK)
	s.Require().Len(read(alice.ID).Clients, 4)

	pair, err := json.Marshal(map[string]string{"userAgent": ua, "hwid": "abc"})
	s.Require().NoError(err)
	post(recordPath, string(pair), http.StatusOK)

	h = read(alice.ID)
	s.Require().Len(h.Clients, 3)

	for _, c := range h.Clients {
		s.False(c.UserAgent == ua && c.Hwid == "abc")
	}

	post(path(bob.ID)+"/clear", "", http.StatusOK)
	s.Require().Len(read(alice.ID).Clients, 3)
	post(clearPath, "", http.StatusOK)
	post(clearPath, "", http.StatusOK)
	s.Empty(read(alice.ID).Clients)
	checkCounts(alice, 0, 0)
	fetch(ua, "abc")
	checkCounts(alice, 1, 1)

	// With live proxy-providers, adding a plain inbound assignment does not alter the
	// rendered /sub YAML, so existing clients stay current (Mihomo pulls it live).
	editRes, err := s.API().EditUser(alice.ID, []int64{s.InboundID("N1", "smart"), s.InboundID("N1", "force")})
	s.Require().NoError(err)
	s.Require().True(editRes.OK, editRes.Message())
	checkCounts(alice, 1, 1)

	// When a routing rule directly targets an inbound, revoking that inbound drops its
	// wrapper group/provider from the rendered YAML without bumping vN, marking clients
	// outdated (ContentChanged) until they re-fetch.
	forceID := s.InboundID("N1", "force")
	ruleRes, err := s.API().SaveConfig(api.Config{
		ProfileTitle: "DirectRule",
		Rules: []api.ConfigRule{
			{Type: "DOMAIN", Value: "direct.example", Target: api.ConfigRef{Kind: "inbound", InboundID: &forceID}},
			{Type: "MATCH", Target: api.ConfigRef{Kind: "direct"}},
		},
	})
	s.Require().NoError(err)
	s.Require().True(ruleRes.OK, ruleRes.Message())
	fetch(ua, "abc")
	checkCounts(alice, 1, 1)

	beforeEdit := read(alice.ID)
	editRes, err = s.API().EditUser(alice.ID, []int64{s.InboundID("N1", "smart")})
	s.Require().NoError(err)
	s.Require().True(editRes.OK, editRes.Message())

	afterEdit := read(alice.ID)
	s.Equal(beforeEdit.Revision, afterEdit.Revision)
	s.Require().Len(afterEdit.Clients, 1)
	s.False(afterEdit.Clients[0].Current)
	s.True(afterEdit.Clients[0].ContentChanged)
	checkCounts(alice, 0, 1)

	fetch(ua, "abc")
	checkCounts(alice, 1, 1)

	// Changing only the admin description does not alter the rendered subscription.
	descRes, err := s.API().EditUserWith(alice.ID, []int64{s.InboundID("N1", "smart")}, "note")
	s.Require().NoError(err)
	s.Require().True(descRes.OK, descRes.Message())
	checkCounts(alice, 1, 1)
}
