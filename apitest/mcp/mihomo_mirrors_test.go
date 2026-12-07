//go:build apitest

package mcp_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/postlog/subgen/apitest/api"
)

func (s *MCPSuite) TestToolCatalog_Exactly33TypedTools() {
	client := mcp.NewClient(&mcp.Implementation{Name: "apitest-catalog", Version: "1.0.0"}, nil)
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

	listed, err := sess.ListTools(context.Background(), nil)
	s.Require().NoError(err)
	s.Len(listed.Tools, 33)

	names := make(map[string]bool, len(listed.Tools))
	for _, t := range listed.Tools {
		names[t.Name] = true
	}

	// Ensure raw HTTP escape hatches do not exist.
	s.False(names["call_endpoint"])
	s.False(names["get_openapi_spec"])
	s.True(names["get_status"])
	s.True(names["save_node"])
	s.True(names["edit_user"])
	s.True(names["render_user_subscription"])
	s.True(names["patch_mihomo_config"])
	s.True(names["refresh_rule_mirrors"])
}

func (s *MCPSuite) TestMihomoAndMirrorsLifecycle() {
	// 1. get_mihomo_schema.
	schemaRes := s.callTool(testStaticMCPToken, "get_mihomo_schema", nil)
	s.Require().False(schemaRes.IsError)
	s.Contains(schemaRes.Content[0].(*mcp.TextContent).Text, "DOMAIN-SUFFIX")

	// 2. Local rule-provider upstream (allowed in MCPSuite via default apitest env).
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("# rules\nexample.com\n"))
	}))
	defer upstream.Close()

	// 3. check_rule_provider succeeds.
	chkRes := s.callTool(testStaticMCPToken, "check_rule_provider", map[string]any{
		"url":    upstream.URL + "/list.txt",
		"format": "text",
	})
	s.Require().False(chkRes.IsError)

	var chk struct {
		OK      bool   `json:"ok"`
		Outcome string `json:"outcome"`
	}

	s.Require().NoError(json.Unmarshal([]byte(chkRes.Content[0].(*mcp.TextContent).Text), &chk))
	s.True(chk.OK)
	s.Equal("ok", chk.Outcome)

	// 4. validate_mihomo_config catches generated key.
	valBad := s.callTool(testStaticMCPToken, "validate_mihomo_config", map[string]any{
		"groups":                  []any{},
		"rules":                   []any{},
		"providers":               []any{},
		"base_yaml":               "proxies: []\n",
		"profile_title":           "subgen",
		"filename":                "subgen.yaml",
		"profile_update_interval": 24,
	})
	s.Require().False(valBad.IsError)
	s.Contains(valBad.Content[0].(*mcp.TextContent).Text, `"valid":false`)

	// 5. save_mihomo_config saves base config with mirrored provider.
	saveRes := s.callTool(testStaticMCPToken, "save_mihomo_config", map[string]any{
		"groups": []map[string]any{
			{
				"name":    "PROXY",
				"type":    "select",
				"members": []map[string]any{{"kind": "direct"}},
			},
		},
		"rules": []map[string]any{
			{"type": "RULE-SET", "provider_idx": 0, "target": map[string]any{"kind": "group", "group_idx": 0}},
			{"type": "MATCH", "target": map[string]any{"kind": "direct"}},
		},
		"providers": []map[string]any{
			{
				"name":            "direct-test",
				"behavior":        "domain",
				"format":          "text",
				"url":             upstream.URL + "/list.txt",
				"interval":        3600,
				"mirror":          true,
				"mirror_interval": 3600,
			},
		},
		"base_yaml":               "mixed-port: 7890\n",
		"profile_title":           "subgen",
		"filename":                "subgen.yaml",
		"profile_update_interval": 24,
	})
	s.Require().False(saveRes.IsError, "save_mihomo_config failed: %+v", saveRes.Content)

	var saved struct {
		Saved    bool  `json:"saved"`
		ConfigID int64 `json:"config_id"`
		Revision int64 `json:"revision"`
	}

	s.Require().NoError(json.Unmarshal([]byte(saveRes.Content[0].(*mcp.TextContent).Text), &saved))
	s.True(saved.Saved)
	s.Greater(saved.Revision, int64(0))

	// 6. patch_mihomo_config with wrong expected_revision returns revision_mismatch.
	stalePatch := s.callTool(testStaticMCPToken, "patch_mihomo_config", map[string]any{
		"expected_revision": saved.Revision + 99,
		"base_yaml":         "mixed-port: 7891\n",
	})
	s.Require().True(stalePatch.IsError)
	s.Contains(stalePatch.Content[0].(*mcp.TextContent).Text, `"code":"revision_mismatch"`)

	// 7. patch_mihomo_config with matching expected_revision succeeds.
	okPatch := s.callTool(testStaticMCPToken, "patch_mihomo_config", map[string]any{
		"expected_revision": saved.Revision,
		"base_yaml":         "mixed-port: 7891\n",
	})
	s.Require().False(okPatch.IsError, "patch failed: %+v", okPatch.Content)

	// 8. get_mihomo_config reflects the patched base_yaml while preserving providers.
	getCfg := s.callTool(testStaticMCPToken, "get_mihomo_config", nil)
	s.Require().False(getCfg.IsError)
	s.Contains(getCfg.Content[0].(*mcp.TextContent).Text, "mixed-port: 7891")
	s.Contains(getCfg.Content[0].(*mcp.TextContent).Text, "direct-test")

	// 9. list_mihomo_custom_configs reports base exists.
	listCust := s.callTool(testStaticMCPToken, "list_mihomo_custom_configs", nil)
	s.Require().False(listCust.IsError)
	s.Contains(listCust.Content[0].(*mcp.TextContent).Text, `"exists":true`)

	// 10. refresh_rule_mirrors fetches the mirrored provider and list_mirrored_providers shows cached=true.
	refRes := s.callTool(testStaticMCPToken, "refresh_rule_mirrors", map[string]any{"force": true})
	s.Require().False(refRes.IsError, "refresh failed: %+v", refRes.Content)

	var refOut struct {
		Total     int `json:"total"`
		Refreshed int `json:"refreshed"`
		Failed    int `json:"failed"`
	}

	s.Require().NoError(json.Unmarshal([]byte(refRes.Content[0].(*mcp.TextContent).Text), &refOut))
	s.Equal(1, refOut.Total)
	s.Equal(1, refOut.Refreshed)
	s.Equal(0, refOut.Failed)

	mirRes := s.callTool(testStaticMCPToken, "list_mirrored_providers", nil)
	s.Require().False(mirRes.IsError)
	s.Contains(mirRes.Content[0].(*mcp.TextContent).Text, `"cached":true`)
}

// TestMCPRulesetSSRFBlocked verifies that with default production SSRF settings
// (SUBGEN_ALLOW_PRIVATE_RULESETS=false), check_rule_provider blocks loopback and
// cloud metadata URLs without making any network connection.
func TestMCPRulesetSSRFBlocked(t *testing.T) {
	var hits atomic.Int32

	internal := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)

		_, _ = w.Write([]byte("secret-internal-data\n"))
	}))
	defer internal.Close()

	srv := api.StartServerWith(t, api.Options{
		ExtraEnv: []string{
			"SUBGEN_MCP_ENABLED=true",
			"SUBGEN_MCP_TOKEN=" + testStaticMCPToken,
			"SUBGEN_ALLOW_PRIVATE_RULESETS=false",
		},
	})

	client := mcp.NewClient(&mcp.Implementation{Name: "apitest-ssrf", Version: "1.0.0"}, nil)
	tr := &mcp.StreamableClientTransport{
		Endpoint: srv.BaseURL() + "/mcp",
		HTTPClient: &http.Client{
			Transport: bearerRoundTripper{
				base:  http.DefaultTransport,
				token: testStaticMCPToken,
			},
		},
	}

	sess, err := client.Connect(context.Background(), tr, nil)
	require.NoError(t, err)

	defer func() { _ = sess.Close() }()

	res, err := sess.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "check_rule_provider",
		Arguments: map[string]any{"url": internal.URL + "/secret.txt", "format": "text"},
	})
	require.NoError(t, err)
	require.False(t, res.IsError)

	var out struct {
		OK      bool   `json:"ok"`
		Outcome string `json:"outcome"`
		Detail  string `json:"detail"`
	}

	require.NoError(t, json.Unmarshal([]byte(res.Content[0].(*mcp.TextContent).Text), &out))
	assert.False(t, out.OK)
	assert.Equal(t, "unreachable", out.Outcome)
	assert.Contains(t, out.Detail, "public IP")
	assert.Equal(t, int32(0), hits.Load(), "SSRF guard must block loopback before dialing")
}
