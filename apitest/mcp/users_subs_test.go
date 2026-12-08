//go:build apitest

package mcp_test

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/postlog/subgen/apitest/api"
)

func (s *MCPSuite) TestUsersAndSubs_BasicAndScopes() {
	// Empty subgen_list_users succeeds.
	listRes := s.callTool(testStaticMCPToken, "subgen_list_users", nil)
	s.Require().False(listRes.IsError)

	// Empty subgen_get_fleet_snapshot succeeds with 0 nodes.
	fleetRes := s.callTool(testStaticMCPToken, "subgen_get_fleet_snapshot", nil)
	s.Require().False(fleetRes.IsError)

	// Read-only OAuth token is forbidden from mcp:write user mutation.
	redirectURI := "http://127.0.0.1:41997/cb"
	client := s.registerClient("ReadOnly Users Client", redirectURI, "none")

	v, c := pkce("ro-users")
	code := s.authorizeAndGetCode(client.ClientID, redirectURI, c, "mcp:read", "st-rou")
	st, pair := s.exchangeCode(client.ClientID, redirectURI, code, v)
	s.Require().Equal(http.StatusOK, st)

	createRes := s.callTool(pair.AccessToken, "subgen_create_user", map[string]any{
		"name":        "bob",
		"inbound_ids": []int64{1},
	})
	s.Require().True(createRes.IsError)

	var te struct {
		Code string `json:"code"`
	}

	s.Require().NoError(json.Unmarshal([]byte(createRes.Content[0].(*mcp.TextContent).Text), &te))
	s.Equal("forbidden", te.Code)
}

func (s *MCPPanelSuite) TestUsersAndSubscriptionsLifecycle() {
	// Create a node with a Hysteria2 + VLESS inbound on panel1.
	saveRes := s.callTool("subgen_save_node", map[string]any{
		"name":            "MCP-U1",
		"vpn_host":        "127.0.0.1",
		"panel_base_url":  s.p1URL,
		"panel_base_path": "/",
		"token":           s.p1Tok,
		"inbounds": []map[string]any{
			{
				"name": "mcp-u-hy2",
				"port": 1443,
				"kind": "hysteria2",
				"hysteria2": map[string]any{
					"password": "hy2-user-test-pass",
				},
			},
			{
				"name":  "mcp-u-vless",
				"port":  api.N1Smart,
				"kind":  "vless",
				"vless": map[string]any{"network": "tcp", "security": "none"},
			},
		},
	})
	s.Require().False(saveRes.IsError, "subgen_save_node failed: %+v", saveRes.Content)

	var savedNode struct {
		Node struct {
			ID       int64 `json:"id"`
			Inbounds []struct {
				ID   int64  `json:"id"`
				Name string `json:"name"`
			} `json:"inbounds"`
		} `json:"node"`
	}

	s.Require().NoError(json.Unmarshal([]byte(saveRes.Content[0].(*mcp.TextContent).Text), &savedNode))
	nodeID := savedNode.Node.ID

	var hy2ID int64

	for _, inb := range savedNode.Node.Inbounds {
		if inb.Name == "mcp-u-hy2" {
			hy2ID = inb.ID
		}
	}

	s.Require().Greater(hy2ID, int64(0))

	// Create user on the Hysteria2 inbound (fast & deterministic, plus tests full sub pipeline).
	createRes := s.callTool("subgen_create_user", map[string]any{
		"name":        "mcpuser1",
		"inbound_ids": []int64{hy2ID},
		"description": "initial note",
	})
	s.Require().False(createRes.IsError, "subgen_create_user failed: %+v", createRes.Content)

	var created struct {
		User struct {
			ID    int64  `json:"id"`
			Name  string `json:"name"`
			SubID string `json:"sub_id"`
			Links []struct {
				Title string `json:"title"`
				Value string `json:"value"`
			} `json:"links"`
		} `json:"user"`
	}

	s.Require().NoError(json.Unmarshal([]byte(createRes.Content[0].(*mcp.TextContent).Text), &created))
	userID := created.User.ID
	s.Require().NotEmpty(created.User.Links)

	s.T().Cleanup(func() {
		_ = s.callTool("subgen_delete_user", map[string]any{"id": userID})
		_ = s.callTool("subgen_delete_node", map[string]any{"id": nodeID})
	})

	// Patch description only via subgen_edit_user.
	editRes := s.callTool("subgen_edit_user", map[string]any{
		"id":          userID,
		"description": "updated note",
	})
	s.Require().False(editRes.IsError, "subgen_edit_user failed: %+v", editRes.Content)

	// subgen_render_user_subscription returns subscription YAML with live proxy-providers and does NOT record a fetch.
	renderRes := s.callTool("subgen_render_user_subscription", map[string]any{"user_id": userID})
	s.Require().False(renderRes.IsError, "render failed: %+v", renderRes.Content)

	var rendered struct {
		ProxiesCount int    `json:"proxies_count"`
		YAML         string `json:"yaml"`
	}

	s.Require().NoError(json.Unmarshal([]byte(renderRes.Content[0].(*mcp.TextContent).Text), &rendered))
	s.Equal(1, rendered.ProxiesCount)
	s.Contains(rendered.YAML, "proxy-providers:")
	s.Contains(rendered.YAML, "/proxies")
	s.NotContains(rendered.YAML, "hy2-user-test-pass")

	// subgen_render_user_proxy_provider renders the live proxy-provider YAML (including hy2 password) without recording a fetch.
	proxyProvRes := s.callTool("subgen_render_user_proxy_provider", map[string]any{
		"user_id": userID,
		"scope":   "all",
	})
	s.Require().False(proxyProvRes.IsError, "render proxy provider failed: %+v", proxyProvRes.Content)

	var proxyProvOut struct {
		Scope string `json:"scope"`
		URL   string `json:"url"`
		YAML  string `json:"yaml"`
	}

	s.Require().NoError(json.Unmarshal([]byte(proxyProvRes.Content[0].(*mcp.TextContent).Text), &proxyProvOut))
	s.Equal("all", proxyProvOut.Scope)
	s.Contains(proxyProvOut.URL, "/proxies")
	s.Contains(proxyProvOut.YAML, "hy2-user-test-pass")

	clientsRes := s.callTool("subgen_list_user_subscription_clients", map[string]any{"user_id": userID})
	s.Require().False(clientsRes.IsError)

	var clientsOut struct {
		Clients []struct {
			UserAgent string `json:"user_agent"`
			HWID      string `json:"hwid"`
		} `json:"clients"`
	}

	s.Require().NoError(json.Unmarshal([]byte(clientsRes.Content[0].(*mcp.TextContent).Text), &clientsOut))
	s.Empty(clientsOut.Clients, "subgen_render_user_subscription must not record a fetch")

	// Trigger a real /sub fetch with a long User-Agent & HWID and verify sanitization + device naming.
	var subURL string

	for _, l := range created.User.Links {
		if l.Title == "Mihomo" {
			subURL = l.Value
		}
	}

	s.Require().NotEmpty(subURL)

	subReq, err := http.NewRequest(http.MethodGet, subURL, nil)
	s.Require().NoError(err)
	subReq.Header.Set("User-Agent", "ClashMi/1.0.15 platform/ios "+strings.Repeat("x", 300))
	subReq.Header.Set("X-HWID", "hwid-test-123")

	subResp, err := http.DefaultClient.Do(subReq)
	s.Require().NoError(err)

	_ = subResp.Body.Close()
	s.Require().Equal(http.StatusOK, subResp.StatusCode)

	clientsRes2 := s.callTool("subgen_list_user_subscription_clients", map[string]any{"user_id": userID})
	s.Require().False(clientsRes2.IsError)
	s.Require().NoError(json.Unmarshal([]byte(clientsRes2.Content[0].(*mcp.TextContent).Text), &clientsOut))
	s.Require().Len(clientsOut.Clients, 1)
	s.LessOrEqual(len(clientsOut.Clients[0].UserAgent), 256)
	s.Equal("hwid-test-123", clientsOut.Clients[0].HWID)

	// Device name save -> list -> delete, then clear subscription clients.
	saveDev := s.callTool("subgen_save_user_device_name", map[string]any{"user_id": userID, "hwid": "hwid-test-123", "name": "My Phone"})
	s.Require().False(saveDev.IsError)

	listDev := s.callTool("subgen_list_user_device_names", map[string]any{"user_id": userID})
	s.Require().False(listDev.IsError)
	s.Contains(listDev.Content[0].(*mcp.TextContent).Text, "My Phone")

	delDev := s.callTool("subgen_delete_user_device_name", map[string]any{"user_id": userID, "hwid": "hwid-test-123"})
	s.Require().False(delDev.IsError)

	clrRes := s.callTool("subgen_clear_user_subscription_clients", map[string]any{"user_id": userID})
	s.Require().False(clrRes.IsError)

	// Live stats + fleet snapshot.
	liveRes := s.callTool("subgen_get_users_live", map[string]any{"user_ids": []int64{userID}, "refresh": true})
	s.Require().False(liveRes.IsError)

	fleetRes := s.callTool("subgen_get_fleet_snapshot", map[string]any{"include_proxies": true})
	s.Require().False(fleetRes.IsError)
}
