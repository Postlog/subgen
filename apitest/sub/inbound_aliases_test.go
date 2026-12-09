//go:build apitest

package sub_test

import (
	"encoding/json"
	"fmt"
	"net/http"

	"gopkg.in/yaml.v3"
)

func (s *SubPanelSuite) TestInboundAliases() {
	client := s.API()
	id := s.InboundID("N1", "smart")
	name := s.UniqueName("alias")
	created, err := client.CreateUser(name, []int64{id})
	s.Require().NoError(err)
	s.Require().True(created.OK)

	user, err := client.MustFindUser(name)
	s.Require().NoError(err)
	s.T().Cleanup(func() { _, _ = client.DeleteUser(user.ID) })

	ref := map[string]any{"kind": "inbound", "inboundId": id}
	member := map[string]any{"kind": "inbound", "inboundId": id, "alias": "My route"}
	cfg := map[string]any{
		"profileTitle": "Aliased", "filename": "aliases.yaml", "profileUpdateInterval": 1, "proxiesInterval": 3600, "baseYAML": "", "providers": []any{},
		"groups": []any{map[string]any{"name": "Pick", "type": "select", "url": "", "members": []any{member}}},
		"rules":  []any{map[string]any{"type": "MATCH", "target": ref}},
	}
	save := func(alias string, status int) {
		s.T().Helper()

		cfg["inboundAliases"] = []any{}
		if alias != "" {
			cfg["inboundAliases"] = []any{map[string]any{"name": alias, "inboundId": id}}
		}

		body, err := json.Marshal(cfg)
		s.Require().NoError(err)
		resp, err := client.PostRaw("/admin/api/config/mihomo/save", "application/json", body)
		s.Require().NoError(err)
		s.Require().Equal(status, resp.Status, string(resp.Body))
	}
	check := func(want string) {
		s.T().Helper()

		resp, err := client.GetURL(user.Sub.SubURL())
		s.Require().NoError(err)
		s.Require().Equal(http.StatusOK, resp.Status)

		var profile struct {
			Providers map[string]struct {
				URL string `yaml:"url"`
			} `yaml:"proxy-providers"`
			Groups []struct {
				Name   string   `yaml:"name"`
				Hidden bool     `yaml:"hidden"`
				Use    []string `yaml:"use"`
			} `yaml:"proxy-groups"`
			Rules []string `yaml:"rules"`
		}
		s.Require().NoError(yaml.Unmarshal(resp.Body, &profile))
		s.Require().Len(profile.Groups, 2)
		s.Equal("Pick", profile.Groups[0].Name)
		s.Equal([]string{"group-Pick"}, profile.Groups[0].Use)

		wrapper := fmt.Sprintf("_inbound_%d", id)
		s.Equal(wrapper, profile.Groups[1].Name)
		s.True(profile.Groups[1].Hidden)
		s.Equal([]string{"MATCH," + wrapper}, profile.Rules)

		wantByURL := map[string]string{
			profile.Providers["group-Pick"].URL:                  "My route",
			profile.Providers[fmt.Sprintf("inbound-%d", id)].URL: fmt.Sprintf("__subgen_inbound_%d__", id),
			user.Sub.SubURL() + "/proxies":                       want,
		}

		for provURL, wantName := range wantByURL {
			s.Require().NotEmpty(provURL)

			provResp, perr := client.GetURL(provURL)
			s.Require().NoError(perr)
			s.Require().Equal(http.StatusOK, provResp.Status)

			var doc struct {
				Proxies []struct {
					Name string `yaml:"name"`
				} `yaml:"proxies"`
			}
			s.Require().NoError(yaml.Unmarshal(provResp.Body, &doc))
			s.Require().Len(doc.Proxies, 1)
			s.Equal(wantName, doc.Proxies[0].Name)
		}
	}

	s.T().Cleanup(func() {
		delete(cfg, "userId")
		save("", http.StatusOK)
	})

	save("Base smart", http.StatusOK)
	check("Base smart")

	resp, err := client.PostRaw("/admin/api/config/mihomo/custom/create", "application/json", []byte(fmt.Sprintf(`{"userId":%d}`, user.ID)))
	s.Require().NoError(err)
	s.Require().Equal(http.StatusOK, resp.Status)

	cfg["userId"] = user.ID

	check("Base smart")
	save("Personal smart", http.StatusOK)
	check("Personal smart")

	for _, conflict := range []string{"force", "Pick", "DIRECT", "My route"} {
		save(conflict, http.StatusBadRequest)
	}

	check("Personal smart")

	read := func(path string) map[string]any {
		s.T().Helper()

		resp, err := client.GetURL(client.BaseURL() + "/admin/api/config/mihomo" + path)
		s.Require().NoError(err)
		s.Require().Equal(http.StatusOK, resp.Status)

		var config map[string]any
		s.Require().NoError(json.Unmarshal(resp.Body, &config))

		return config
	}
	personal := read(fmt.Sprintf("?user=%d", user.ID))
	s.Equal([]any{float64(id)}, personal["assignedInboundIds"])
	s.Equal([]any{map[string]any{"inboundId": float64(id), "name": "Base smart"}}, read("")["inboundAliases"])
	save("", http.StatusOK)
	check("smart")
}
