//go:build apitest

package sub_test

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/postlog/subgen/apitest/api"
)

func (s *SubPanelSuite) TestDeviceNames() {
	name := s.UniqueName("device")
	created, err := s.API().CreateUser(name, []int64{s.InboundID("N1", "smart")})
	s.Require().NoError(err)
	s.Require().True(created.OK)
	u, err := s.API().MustFindUser(name)
	s.Require().NoError(err)
	s.T().Cleanup(func() { _, _ = s.API().DeleteUser(u.ID) })

	root := fmt.Sprintf("/admin/api/users/%d/", u.ID)

	const payload = `{"hwid":"serial","name":"  Work 📱  "}`

	post := func(c *api.Client, path, body string, status int) {
		res, err := c.PostRaw(root+path, "application/json", []byte(body))
		s.Require().NoError(err)
		s.Require().Equal(status, res.Status, string(res.Body))
	}
	guest := api.New(s.API().BaseURL())
	res, err := guest.Get(root + "device-names")
	s.Require().NoError(err)
	s.Equal(http.StatusUnauthorized, res.Status)
	post(guest, "device-names/save", payload, http.StatusUnauthorized)
	post(guest, "device-names/delete", payload, http.StatusUnauthorized)
	post(s.API(), "device-names/save", payload, http.StatusNotFound)
	post(s.API(), "device-names/save", `{"hwid":"serial","name":" "}`, http.StatusBadRequest)

	fetch := func(ua string) {
		req, err := http.NewRequestWithContext(s.T().Context(), http.MethodGet, u.Sub.SubURL(), nil)
		s.Require().NoError(err)
		req.Header.Set("User-Agent", ua)
		req.Header.Set("X-HWID", "serial")
		resp, err := http.DefaultClient.Do(req)
		s.Require().NoError(err)
		s.Require().NoError(resp.Body.Close())
		s.Require().Equal(http.StatusOK, resp.StatusCode)
	}
	fetch("old")
	fetch("new")
	post(s.API(), "device-names/save", payload, http.StatusOK)

	readNames := func() []string {
		r, err := s.API().Get(root + "subscription-clients")
		s.Require().NoError(err)
		s.Require().Equal(http.StatusOK, r.Status)

		var body struct{ Clients []struct{ DeviceName string } }
		s.Require().NoError(json.Unmarshal(r.Body, &body))

		var names []string
		for _, c := range body.Clients {
			names = append(names, c.DeviceName)
		}

		return names
	}
	s.Equal([]string{"Work 📱", "Work 📱"}, readNames())
	post(s.API(), "subscription-clients/clear", "", http.StatusOK)
	res, err = s.API().Get(root + "device-names?page=1")
	s.Require().NoError(err)
	s.Require().Equal(http.StatusOK, res.Status)
	s.JSONEq(`{"devices":[{"hwid":"serial","name":"Work 📱"}],"hasMore":false}`, string(res.Body))
	fetch("again")
	s.Equal([]string{"Work 📱"}, readNames())
	post(s.API(), "device-names/delete", `{"hwid":"serial"}`, http.StatusOK)
	s.Equal([]string{""}, readNames())
}
