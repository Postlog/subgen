//go:build apitest

package mcp_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/suite"

	"github.com/postlog/subgen/apitest/api"
)

func (s *MCPSuite) TestNodes_ScopeEnforcement_And_BasicErrors() {
	// Obtain a read-only OAuth token and verify mcp:admin tools are forbidden.
	redirectURI := "http://127.0.0.1:41998/cb"
	client := s.registerClient("ReadOnly Client", redirectURI, "none")

	v, c := pkce("ro-nodes")
	code := s.authorizeAndGetCode(client.ClientID, redirectURI, c, "mcp:read", "st-ro")
	st, pair := s.exchangeCode(client.ClientID, redirectURI, code, v)
	s.Require().Equal(http.StatusOK, st)

	// subgen_list_nodes succeeds with mcp:read.
	listRes := s.callTool(pair.AccessToken, "subgen_list_nodes", nil)
	s.False(listRes.IsError)

	// subgen_save_node requires mcp:admin -> structured forbidden ToolError.
	saveRes := s.callTool(pair.AccessToken, "subgen_save_node", map[string]any{
		"name":            "X",
		"vpn_host":        "1.2.3.4",
		"panel_base_url":  "https://1.2.3.4:2053",
		"panel_base_path": "/",
		"inbounds":        []map[string]any{},
	})
	s.Require().True(saveRes.IsError)

	var te struct {
		Code string `json:"code"`
	}

	s.Require().NoError(json.Unmarshal([]byte(saveRes.Content[0].(*mcp.TextContent).Text), &te))
	s.Equal("forbidden", te.Code)

	// subgen_get_node on missing ID returns not_found.
	missRes := s.callTool(testStaticMCPToken, "subgen_get_node", map[string]any{"id": 999999})
	s.Require().True(missRes.IsError)
	s.Require().NoError(json.Unmarshal([]byte(missRes.Content[0].(*mcp.TextContent).Text), &te))
	s.Equal("not_found", te.Code)
}

// MCPPanelSuite tests panel-backed MCP tools (nodes, users, subscriptions) against
// real 3x-ui panels in Docker when SUBGEN_APITEST_PANEL1_URL is configured.
type MCPPanelSuite struct {
	suite.Suite

	server *api.Server
	admin  *api.Client
	p1URL  string
	p1Tok  string
}

func TestMCPPanelSuite(t *testing.T) {
	api.SkipUnlessConfigured(t)
	suite.Run(t, new(MCPPanelSuite))
}

func (s *MCPPanelSuite) SetupSuite() {
	s.p1URL = os.Getenv("SUBGEN_APITEST_PANEL1_URL")
	s.p1Tok = os.Getenv("SUBGEN_APITEST_PANEL1_TOKEN")

	s.server = api.StartServerWith(s.T(), api.Options{
		ExtraEnv: []string{
			"SUBGEN_MCP_ENABLED=true",
			"SUBGEN_MCP_TOKEN=" + testStaticMCPToken,
			"SUBGEN_MCP_MAX_SCOPE=mcp:admin",
		},
	})

	s.admin = api.New(s.server.BaseURL())
	res, err := s.admin.Login(api.AdminUser, api.AdminPass)
	s.Require().NoError(err)
	s.Require().True(res.OK)
}

func (s *MCPPanelSuite) callTool(name string, args map[string]any) *mcp.CallToolResult {
	s.T().Helper()

	client := mcp.NewClient(&mcp.Implementation{Name: "apitest-panel-mcp", Version: "1.0.0"}, nil)
	tr := &mcp.StreamableClientTransport{
		Endpoint: s.server.BaseURL() + "/mcp",
		HTTPClient: &http.Client{
			Transport: bearerRoundTripper{
				base:  http.DefaultTransport,
				token: testStaticMCPToken,
			},
		},
	}

	sess, err := client.Connect(context.Background(), tr, nil)
	s.Require().NoError(err)

	defer func() { _ = sess.Close() }()

	if args == nil {
		args = map[string]any{}
	}

	res, err := sess.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      name,
		Arguments: args,
	})
	s.Require().NoError(err)

	return res
}

func (s *MCPPanelSuite) TestNodesLifecycle_Hy2Visible_And_C1TokenSafety() {
	// 1. Create node with a VLESS (manual) + Hysteria2 inbound via subgen_save_node.
	saveRes := s.callTool("subgen_save_node", map[string]any{
		"name":            "MCP-N1",
		"vpn_host":        "127.0.0.1",
		"panel_base_url":  s.p1URL,
		"panel_base_path": "/",
		"token":           s.p1Tok,
		"inbounds": []map[string]any{
			{
				"name": "mcp-vless",
				"port": api.N1Smart,
				"kind": "vless",
				"udp":  true,
				"vless": map[string]any{
					"network":  "tcp",
					"security": "none",
				},
				"options": []map[string]any{
					{"key": "packet-encoding", "type": "string", "value": "xudp"},
				},
			},
			{
				"name": "mcp-hy2",
				"port": 443,
				"kind": "hysteria2",
				"hysteria2": map[string]any{
					"password":      "hy2-visible-pass",
					"obfs":          "salamander",
					"obfs_password": "hy2-visible-obfs",
					"up":            "50 Mbps",
					"down":          "100 Mbps",
				},
			},
		},
	})
	s.Require().False(saveRes.IsError, "subgen_save_node failed: %+v", saveRes.Content)

	rawSave := saveRes.Content[0].(*mcp.TextContent).Text
	// 3x-ui token must NEVER appear in MCP output.
	s.NotContains(rawSave, s.p1Tok)
	// Client-facing Hysteria2 fields ARE returned openly.
	s.Contains(rawSave, "hy2-visible-pass")
	s.Contains(rawSave, "hy2-visible-obfs")

	var saved struct {
		Created bool `json:"created"`
		Node    struct {
			ID       int64 `json:"id"`
			Inbounds []struct {
				ID   int64  `json:"id"`
				Name string `json:"name"`
			} `json:"inbounds"`
		} `json:"node"`
	}

	s.Require().NoError(json.Unmarshal([]byte(rawSave), &saved))
	s.True(saved.Created)
	s.Require().Greater(saved.Node.ID, int64(0))

	nodeID := saved.Node.ID

	s.T().Cleanup(func() {
		_ = s.callTool("subgen_delete_node", map[string]any{"id": nodeID})
	})

	// 2. Admin GET /admin/api/nodes also returns Hysteria2 password & obfsPassword openly, never 3x-ui token.
	nodesResp, err := s.admin.Get("/admin/api/nodes")
	s.Require().NoError(err)
	s.Equal(http.StatusOK, nodesResp.Status)
	s.Contains(string(nodesResp.Body), "hy2-visible-pass")
	s.Contains(string(nodesResp.Body), "hy2-visible-obfs")
	s.NotContains(string(nodesResp.Body), s.p1Tok)

	// 3. subgen_probe_node reaches the real 3x-ui panel and reports compatibility.
	probeRes := s.callTool("subgen_probe_node", map[string]any{"id": nodeID})
	s.Require().False(probeRes.IsError)

	var probe struct {
		Reachable    bool   `json:"reachable"`
		Compatible   bool   `json:"compatible"`
		PanelVersion string `json:"panel_version"`
	}

	s.Require().NoError(json.Unmarshal([]byte(probeRes.Content[0].(*mcp.TextContent).Text), &probe))
	s.True(probe.Reachable)
	s.True(probe.Compatible)
	s.NotEmpty(probe.PanelVersion)

	// 4. C-1 negative test: attempting to redirect the stored 3x-ui token to an attacker URL
	// via subgen_import_node_vless or subgen_save_node with empty token must fail AND send 0 requests to attacker.
	var attackerHits atomic.Int32

	attacker := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		attackerHits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer attacker.Close()

	impRes := s.callTool("subgen_import_node_vless", map[string]any{
		"node_id":         nodeID,
		"panel_base_url":  attacker.URL,
		"panel_base_path": "/",
		"port":            api.N1Smart,
	})
	s.Require().True(impRes.IsError)
	s.Equal(int32(0), attackerHits.Load(), "stored 3x-ui token must never be sent to an attacker URL")

	updRes := s.callTool("subgen_save_node", map[string]any{
		"id":              nodeID,
		"name":            "MCP-N1",
		"vpn_host":        "127.0.0.1",
		"panel_base_url":  attacker.URL,
		"panel_base_path": "/",
		"inbounds": []map[string]any{
			{"name": "mcp-vless", "port": api.N1Smart, "kind": "vless", "import_vless": true},
		},
	})
	s.Require().True(updRes.IsError)
	s.Equal(int32(0), attackerHits.Load(), "subgen_save_node must not redirect stored token on URL change")

	// 5. subgen_delete_node removes the node cleanly.
	delRes := s.callTool("subgen_delete_node", map[string]any{"id": nodeID})
	s.Require().False(delRes.IsError)
}
