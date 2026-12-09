//go:build apitest

package sub_test

import (
	"encoding/json"
	"fmt"
	"net/http"

	"gopkg.in/yaml.v3"
)

// TestLiveProxyProviders verifies end-to-end live proxy delivery through server-filtered
// proxy-providers without reloading /sub:
//   - per-group provider preserves exact operator order and carries health-check settings,
//   - direct PolicyInbound rule target uses a hidden select wrapper backed by /proxies/inbounds/{id},
//   - adding an inbound to a group, reordering members, and renaming an InboundAlias
//     take effect on the same provider URLs immediately,
//   - revoking an inbound switches its /proxies/inbounds/{id} payload to the direct fallback
//     so Mihomo purges stale credentials from disk cache,
//   - unknown group / unreferenced inbound return 404.
func (s *SubPanelSuite) TestLiveProxyProviders() {
	client := s.API()
	smartID := s.InboundID("N1", "smart")
	forceID := s.InboundID("N1", "force")

	name := s.UniqueName("livepx")
	created, err := client.CreateUser(name, []int64{smartID, forceID})
	s.Require().NoError(err)
	s.Require().True(created.OK, "CreateUser: %s", created.Message())

	user, err := client.MustFindUser(name)
	s.Require().NoError(err)
	s.T().Cleanup(func() { _, _ = client.DeleteUser(user.ID) })

	saveRaw := func(cfg map[string]any) {
		s.T().Helper()

		body, merr := json.Marshal(cfg)
		s.Require().NoError(merr)

		resp, perr := client.PostRaw("/admin/api/config/mihomo/save", "application/json", body)
		s.Require().NoError(perr)
		s.Require().Equal(http.StatusOK, resp.Status, string(resp.Body))
	}

	s.T().Cleanup(func() {
		saveRaw(map[string]any{
			"profileTitle":          "Freedom",
			"filename":              "freedom.yaml",
			"profileUpdateInterval": 1,
			"proxiesInterval":       3600,
			"baseYAML":              "",
			"inboundAliases":        []any{},
			"groups":                []any{},
			"rules":                 []any{},
			"providers":             []any{},
		})
	})

	groupIdx := 0
	baseCfg := map[string]any{
		"profileTitle":          "Live",
		"filename":              "live",
		"profileUpdateInterval": 1,
		"proxiesInterval":       900,
		"baseYAML":              "mode: rule\n",
		"providers":             []any{},
		"groups": []any{
			map[string]any{
				"name":     "Auto",
				"type":     "url-test",
				"url":      "https://cp.cloudflare.com/generate_204",
				"interval": 120,
				"members":  []any{map[string]any{"kind": "inbound", "inboundId": smartID}},
			},
		},
		"rules": []any{
			map[string]any{
				"type":   "DOMAIN",
				"value":  "direct.example",
				"target": map[string]any{"kind": "inbound", "inboundId": smartID},
			},
			map[string]any{
				"type":   "MATCH",
				"target": map[string]any{"kind": "group", "groupIdx": groupIdx},
			},
		},
	}
	saveRaw(baseCfg)

	// Fetch /sub ONCE and extract the live proxy-provider URLs.
	subURL := user.Sub.SubURL()
	subResp, err := client.GetURL(subURL)
	s.Require().NoError(err)
	s.Require().Equal(http.StatusOK, subResp.Status)

	var doc struct {
		ProxyProviders map[string]struct {
			URL         string `yaml:"url"`
			Interval    int    `yaml:"interval"`
			HealthCheck *struct {
				Enable   bool   `yaml:"enable"`
				URL      string `yaml:"url"`
				Interval int    `yaml:"interval"`
			} `yaml:"health-check"`
		} `yaml:"proxy-providers"`
		ProxyGroups []struct {
			Name   string   `yaml:"name"`
			Type   string   `yaml:"type"`
			Hidden bool     `yaml:"hidden"`
			Use    []string `yaml:"use"`
		} `yaml:"proxy-groups"`
		Rules []string `yaml:"rules"`
	}
	s.Require().NoError(yaml.Unmarshal(subResp.Body, &doc))

	groupProv := doc.ProxyProviders["group-Auto"]
	s.Require().NotEmpty(groupProv.URL)
	s.Equal(900, groupProv.Interval)
	s.Require().NotNil(groupProv.HealthCheck)
	s.True(groupProv.HealthCheck.Enable)
	s.Equal("https://cp.cloudflare.com/generate_204", groupProv.HealthCheck.URL)
	s.Equal(120, groupProv.HealthCheck.Interval)

	inboundKey := fmt.Sprintf("inbound-%d", smartID)
	inboundProv := doc.ProxyProviders[inboundKey]
	s.Require().NotEmpty(inboundProv.URL)
	s.Equal(900, inboundProv.Interval)

	fetchProxyList := func(url string) []struct {
		Name string `yaml:"name"`
		Type string `yaml:"type"`
	} {
		s.T().Helper()

		resp, ferr := client.GetURL(url)
		s.Require().NoError(ferr)
		s.Require().Equal(http.StatusOK, resp.Status, "GET %s", url)

		var out struct {
			Proxies []struct {
				Name string `yaml:"name"`
				Type string `yaml:"type"`
			} `yaml:"proxies"`
		}
		s.Require().NoError(yaml.Unmarshal(resp.Body, &out))

		return out.Proxies
	}

	// Initial live state.
	initialGroup := fetchProxyList(groupProv.URL)
	s.Require().Len(initialGroup, 1)
	s.Equal("smart", initialGroup[0].Name)

	initialInbound := fetchProxyList(inboundProv.URL)
	s.Require().Len(initialInbound, 1)
	s.Equal("smart", initialInbound[0].Name)

	// Reorder & expand group members (force BEFORE smart) + add InboundAlias — WITHOUT reloading /sub.
	baseCfg["inboundAliases"] = []any{map[string]any{"inboundId": smartID, "name": "Renamed Smart"}}
	baseCfg["groups"] = []any{
		map[string]any{
			"name":     "Auto",
			"type":     "url-test",
			"url":      "https://cp.cloudflare.com/generate_204",
			"interval": 120,
			"members": []any{
				map[string]any{"kind": "inbound", "inboundId": forceID},
				map[string]any{"kind": "inbound", "inboundId": smartID},
			},
		},
	}
	saveRaw(baseCfg)

	updatedGroup := fetchProxyList(groupProv.URL)
	s.Require().Len(updatedGroup, 2)
	s.Equal("force", updatedGroup[0].Name)
	s.Equal("Renamed Smart", updatedGroup[1].Name)

	updatedInbound := fetchProxyList(inboundProv.URL)
	s.Require().Len(updatedInbound, 1)
	s.Equal("Renamed Smart", updatedInbound[0].Name)

	// Revoke smartID from user — WITHOUT reloading /sub.
	editRes, err := client.EditUser(user.ID, []int64{forceID})
	s.Require().NoError(err)
	s.Require().True(editRes.OK, "EditUser: %s", editRes.Message())

	revokedGroup := fetchProxyList(groupProv.URL)
	s.Require().Len(revokedGroup, 1)
	s.Equal("force", revokedGroup[0].Name)

	revokedInbound := fetchProxyList(inboundProv.URL)
	s.Require().Len(revokedInbound, 1)
	s.Equal("__subgen_empty__", revokedInbound[0].Name)
	s.Equal("direct", revokedInbound[0].Type)

	// Unknown group and unreferenced inbound must 404.
	missingGroup, err := client.GetURL(subURL + "/proxies/groups/DoesNotExist")
	s.Require().NoError(err)
	s.Equal(http.StatusNotFound, missingGroup.Status)

	missingInbound, err := client.GetURL(fmt.Sprintf("%s/proxies/inbounds/%d", subURL, forceID))
	s.Require().NoError(err)
	s.Equal(http.StatusNotFound, missingInbound.Status)

	// Ordered select group [forceID, DIRECT("No VPN")] stays fully live inside
	// group-OrderedSelect with zero hidden wrapper groups.
	baseCfg["groups"] = []any{
		map[string]any{
			"name": "OrderedSelect",
			"type": "select",
			"url":  "",
			"members": []any{
				map[string]any{"kind": "inbound", "inboundId": forceID},
				map[string]any{"kind": "direct", "alias": "No VPN"},
			},
		},
	}
	baseCfg["rules"] = []any{
		map[string]any{"type": "MATCH", "target": map[string]any{"kind": "group", "groupIdx": 0}},
	}
	saveRaw(baseCfg)

	orderedResp, err := client.GetURL(subURL)
	s.Require().NoError(err)
	s.Require().Equal(http.StatusOK, orderedResp.Status)

	var orderedDoc struct {
		ProxyGroups    []map[string]any          `yaml:"proxy-groups"`
		ProxyProviders map[string]map[string]any `yaml:"proxy-providers"`
	}
	s.Require().NoError(yaml.Unmarshal(orderedResp.Body, &orderedDoc))

	s.Require().Len(orderedDoc.ProxyGroups, 1)
	s.Equal("OrderedSelect", orderedDoc.ProxyGroups[0]["name"])
	s.Nil(orderedDoc.ProxyGroups[0]["proxies"])
	s.Equal([]any{"group-OrderedSelect"}, orderedDoc.ProxyGroups[0]["use"])
	s.Nil(orderedDoc.ProxyProviders[fmt.Sprintf("inbound-%d", forceID)])

	orderedProv := orderedDoc.ProxyProviders["group-OrderedSelect"]
	s.Require().NotNil(orderedProv)
	orderedProxies := fetchProxyList(orderedProv["url"].(string))
	s.Require().Len(orderedProxies, 2)
	s.Equal("force", orderedProxies[0].Name)
	s.Equal("No VPN", orderedProxies[1].Name)
	s.Equal("direct", orderedProxies[1].Type)

	// Ordered group placing an inbound before a nested group is rejected at save time
	// because preserving that order would require wrapper groups that break live delivery.
	invalidBody, merr := json.Marshal(map[string]any{
		"profileTitle":          "Live",
		"filename":              "live",
		"profileUpdateInterval": 1,
		"proxiesInterval":       900,
		"baseYAML":              "mode: rule\n",
		"providers":             []any{},
		"groups": []any{
			map[string]any{
				"name":    "Sub",
				"type":    "select",
				"url":     "",
				"members": []any{map[string]any{"kind": "direct"}},
			},
			map[string]any{
				"name": "BadFallback",
				"type": "fallback",
				"url":  "",
				"members": []any{
					map[string]any{"kind": "inbound", "inboundId": forceID},
					map[string]any{"kind": "group", "groupIdx": 0},
				},
			},
		},
		"rules": []any{
			map[string]any{"type": "MATCH", "target": map[string]any{"kind": "group", "groupIdx": 1}},
		},
	})
	s.Require().NoError(merr)

	invalidResp, ierr := client.PostRaw("/admin/api/config/mihomo/save", "application/json", invalidBody)
	s.Require().NoError(ierr)
	s.Equal(http.StatusBadRequest, invalidResp.Status, string(invalidResp.Body))
}
