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
	old := s.createUser(s.userName(), "N1")
	fresh := s.createUser(s.userName(), "N2")
	custom := s.createUser(s.userName(), "N1")
	pre := s.RequireClient(s.Pan1(), api.N1Smart, old.Name)
	res, err := s.API().PostRaw("/admin/api/config/mihomo/custom/create", "application/json", fmt.Appendf(nil, `{"userId":%d}`, custom.ID))
	s.Require().NoError(err)
	s.Require().Equal(http.StatusOK, res.Status, string(res.Body))

	id := s.InboundID("N1", "force")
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

	s.Equal(pre, s.RequireClient(s.Pan1(), api.N1Smart, old.Name))
	s.Equal(pre, s.RequireClient(s.Pan1(), api.N1Force, old.Name))
	s.Equal(pre, s.subProxies(old)["force"])
	s.Equal(s.RequireClient(s.Pan1(), api.N1Force, fresh.Name), s.subProxies(fresh)["force"])
	s.RequireNoClient(s.Pan1(), api.N1Force, custom.Name)
}
