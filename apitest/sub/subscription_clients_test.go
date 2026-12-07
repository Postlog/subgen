//go:build apitest

package sub_test

import (
	"fmt"
	"net/http"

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
	check := func(id int64, want string) {
		res, err := s.API().Get(path(id))
		s.Require().NoError(err)
		s.Require().Equal(http.StatusOK, res.Status)
		s.JSONEq(want, string(res.Body))
	}

	unauth, err := api.New(s.API().BaseURL()).Get(path(alice.ID))
	s.Require().NoError(err)
	s.Equal(http.StatusUnauthorized, unauth.Status)
	missing, err := s.API().Get(path(-1))
	s.Require().NoError(err)
	s.Equal(http.StatusNotFound, missing.Status)

	const empty = `{"clients":[]}`
	check(alice.ID, empty)

	const ua = "ClashMi/1.2 platform/ios ClashMeta/1.19; mihomo/1.19"
	for _, headers := range [][2]string{{ua, "abc"}, {ua, "abc"}, {ua, "xyz"}, {"", "xyz"}, {"custom agent", ""}} {
		req, err := http.NewRequestWithContext(s.T().Context(), http.MethodGet, alice.Sub.SubURL(), nil)
		s.Require().NoError(err)
		req.Header.Set("User-Agent", headers[0])

		if headers[1] != "" {
			req.Header.Set("X-HWID", headers[1])
		}

		res, err := http.DefaultClient.Do(req)
		s.Require().NoError(err)
		s.Require().NoError(res.Body.Close())
		s.Require().Equal(http.StatusOK, res.StatusCode)
	}

	check(alice.ID, `{"clients":[
 {"userAgent":"","label":"","hwid":"xyz"},
 {"userAgent":"ClashMi/1.2 platform/ios ClashMeta/1.19; mihomo/1.19","label":"Clash Mi 1.2 · iOS","hwid":"abc"},
 {"userAgent":"ClashMi/1.2 platform/ios ClashMeta/1.19; mihomo/1.19","label":"Clash Mi 1.2 · iOS","hwid":"xyz"},
 {"userAgent":"custom agent","label":"custom agent","hwid":""}
 ]}`)
	check(bob.ID, empty)
}
