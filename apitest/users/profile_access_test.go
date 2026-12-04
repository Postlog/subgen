//go:build apitest

package users_test

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/postlog/subgen/apitest/api"
)

// Verify both panel paths and replay through the public admin endpoint.
func (s *UserSuite) TestBaseProfileGrant() {
	for _, tc := range []struct {
		node, other          string
		panel                api.Panel
		smartPort, forcePort int
	}{
		{"N1", "N2", s.Pan1(), api.N1Smart, api.N1Force},
		{"N2", "N1", s.Pan2(), api.N2Smart, api.N2Force},
	} {
		s.Run(tc.node, func() { s.checkProfileGrant(tc.node, tc.other, tc.panel, tc.smartPort, tc.forcePort) })
	}
}

func (s *UserSuite) checkProfileGrant(node, other string, panel api.Panel, smartPort, forcePort int) {
	old := s.createUser(s.userName(), node)
	fresh := s.createUser(s.userName(), other)
	custom := s.createUser(s.userName(), node)
	pre := s.RequireClient(panel, smartPort, old.Name)
	res, err := s.API().PostRaw("/admin/api/config/mihomo/custom/create", "application/json", fmt.Appendf(nil, `{"userId":%d}`, custom.ID))
	s.Require().NoError(err)
	s.Require().Equal(http.StatusOK, res.Status, string(res.Body))

	id := s.InboundID(node, fixtureInbound(node, "force"))
	for _, count := range []int{2, 0} {
		res, err = s.API().PostRaw("/admin/api/config/mihomo/access", "application/json", fmt.Appendf(nil, `{"inboundId":%d}`, id))
		s.Require().NoError(err)
		s.Require().Equal(http.StatusOK, res.Status, string(res.Body))

		var batch struct {
			Granted int
			Failed  []string
			Next    int64
		}
		s.Require().NoError(json.Unmarshal(res.Body, &batch))
		s.Require().Empty(batch.Failed)
		s.Require().Zero(batch.Next)
		s.Require().Equal(count, batch.Granted)
	}

	s.Equal(pre, s.RequireClient(panel, smartPort, old.Name))
	s.Equal(pre, s.RequireClient(panel, forcePort, old.Name))
	s.Equal(pre, s.subProxies(old)[fixtureInbound(node, "force")])
	s.Equal(s.RequireClient(panel, forcePort, fresh.Name), s.subProxies(fresh)[fixtureInbound(node, "force")])
	s.RequireNoClient(panel, forcePort, custom.Name)
}
