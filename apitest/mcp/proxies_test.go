//go:build apitest

package mcp_test

import (
	"encoding/json"
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func (s *MCPSuite) TestProxies_ScopeEnforcement_And_Lifecycle() {
	// Read-only OAuth token can list proxies (without passwords), but cannot reveal passwords, mutate, or probe.
	redirectURI := "http://127.0.0.1:41996/cb"
	client := s.registerClient("ReadOnly Proxies Client", redirectURI, "none")

	v, c := pkce("ro-proxies")
	code := s.authorizeAndGetCode(client.ClientID, redirectURI, c, "mcp:read", "st-ro-px")
	st, pair := s.exchangeCode(client.ClientID, redirectURI, code, v)
	s.Require().Equal(http.StatusOK, st)

	listRes := s.callTool(pair.AccessToken, "subgen_list_proxies", nil)
	s.False(listRes.IsError)

	// show_password=true requires mcp:admin.
	revealRO := s.callTool(pair.AccessToken, "subgen_list_proxies", map[string]any{"show_password": true})
	s.Require().True(revealRO.IsError)

	var te struct {
		Code string `json:"code"`
	}

	s.Require().NoError(json.Unmarshal([]byte(revealRO.Content[0].(*mcp.TextContent).Text), &te))
	s.Equal("forbidden", te.Code)

	for _, toolName := range []string{"subgen_save_proxy", "subgen_delete_proxy", "subgen_test_proxy"} {
		args := map[string]any{}

		switch toolName {
		case "subgen_save_proxy":
			args = map[string]any{"name": "P", "url": "socks5://127.0.0.1:1080"}
		case "subgen_delete_proxy":
			args = map[string]any{"id": 1}
		case "subgen_test_proxy":
			args = map[string]any{"url": "socks5://127.0.0.1:1080"}
		}

		res := s.callTool(pair.AccessToken, toolName, args)
		s.Require().True(res.IsError, "tool %s must be forbidden for mcp:read", toolName)

		s.Require().NoError(json.Unmarshal([]byte(res.Content[0].(*mcp.TextContent).Text), &te))
		s.Equal("forbidden", te.Code)
	}

	// Admin token: create a proxy with separate username/password; password stays hidden by default.
	createRes := s.callTool(testStaticMCPToken, "subgen_save_proxy", map[string]any{
		"name":     "MCP Proxy",
		"url":      "socks5://127.0.0.1:10899",
		"username": "alice",
		"password": "super-secret",
		"enabled":  true,
	})
	s.Require().False(createRes.IsError, createRes.Content[0].(*mcp.TextContent).Text)
	s.NotContains(createRes.Content[0].(*mcp.TextContent).Text, "super-secret")

	var created struct {
		Created bool `json:"created"`
		Proxy   struct {
			ID          int64  `json:"id"`
			Name        string `json:"name"`
			URL         string `json:"url"`
			RedactedURL string `json:"redacted_url"`
			Username    string `json:"username"`
			HasPassword bool   `json:"has_password"`
			Password    string `json:"password"`
			Enabled     bool   `json:"enabled"`
		} `json:"proxy"`
	}

	s.Require().NoError(json.Unmarshal([]byte(createRes.Content[0].(*mcp.TextContent).Text), &created))
	s.True(created.Created)
	s.Positive(created.Proxy.ID)
	s.Equal("socks5://127.0.0.1:10899", created.Proxy.URL)
	s.Equal("alice", created.Proxy.Username)
	s.True(created.Proxy.HasPassword)
	s.Empty(created.Proxy.Password)
	s.Equal("socks5://alice:•••••@127.0.0.1:10899", created.Proxy.RedactedURL)

	// Admin token with show_password=true reveals the plaintext password.
	revealAdmin := s.callTool(testStaticMCPToken, "subgen_list_proxies", map[string]any{"show_password": true})
	s.Require().False(revealAdmin.IsError)
	s.Contains(revealAdmin.Content[0].(*mcp.TextContent).Text, `"password":"super-secret"`)

	// Update name/enabled while omitting url/username/password -> stored URL & credentials are preserved.
	updateRes := s.callTool(testStaticMCPToken, "subgen_save_proxy", map[string]any{
		"id":      created.Proxy.ID,
		"name":    "MCP Proxy Renamed",
		"enabled": false,
	})
	s.Require().False(updateRes.IsError, updateRes.Content[0].(*mcp.TextContent).Text)
	s.NotContains(updateRes.Content[0].(*mcp.TextContent).Text, "super-secret")

	var updated struct {
		Created bool `json:"created"`
		Proxy   struct {
			Name        string `json:"name"`
			RedactedURL string `json:"redacted_url"`
			Username    string `json:"username"`
			HasPassword bool   `json:"has_password"`
			Enabled     bool   `json:"enabled"`
		} `json:"proxy"`
	}

	s.Require().NoError(json.Unmarshal([]byte(updateRes.Content[0].(*mcp.TextContent).Text), &updated))
	s.False(updated.Created)
	s.Equal("MCP Proxy Renamed", updated.Proxy.Name)
	s.False(updated.Proxy.Enabled)
	s.Equal("alice", updated.Proxy.Username)
	s.True(updated.Proxy.HasPassword)
	s.Equal("socks5://alice:•••••@127.0.0.1:10899", updated.Proxy.RedactedURL)

	// Delete the proxy cleanly.
	delRes := s.callTool(testStaticMCPToken, "subgen_delete_proxy", map[string]any{
		"id": created.Proxy.ID,
	})
	s.Require().False(delRes.IsError)
}
