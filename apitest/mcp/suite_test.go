//go:build apitest

// Package mcp_test exercises subgen's built-in MCP Streamable HTTP server and OAuth 2.1
// authorization server end-to-end against a real spawned subgen process.
package mcp_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/suite"

	"github.com/postlog/subgen/apitest/api"
)

const testStaticMCPToken = "apitest-static-mcp-bearer-token-0123456789abcdef"

// MCPSuite boots a subgen server with MCP enabled (no 3x-ui panels required) and verifies
// OAuth 2.1 discovery, DCR, consent CSRF, PKCE S256, token rotation/revocation, static
// Bearer, HTTP hardening, admin session management, and the system toolset.
type MCPSuite struct {
	suite.Suite

	server  *api.Server
	admin   *api.Client
	http    *http.Client
	roToken string
}

func TestMCPSuite(t *testing.T) {
	suite.Run(t, new(MCPSuite))
}

func (s *MCPSuite) SetupSuite() {
	s.server = api.StartServerWith(s.T(), api.Options{
		ExtraEnv: []string{
			"SUBGEN_MCP_ENABLED=true",
			"SUBGEN_MCP_TOKEN=" + testStaticMCPToken,
			"SUBGEN_MCP_MAX_SCOPE=mcp:admin",
			"SUBGEN_MCP_DCR_ENABLED=true",
		},
	})

	s.admin = api.New(s.server.BaseURL())
	res, err := s.admin.Login(api.AdminUser, api.AdminPass)
	s.Require().NoError(err)
	s.Require().True(res.OK, "admin login must succeed: %s", res.Message())

	s.http = &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

type bearerRoundTripper struct {
	base  http.RoundTripper
	token string
}

func (b bearerRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	r2 := r.Clone(r.Context())
	r2.Header.Set("Authorization", "Bearer "+b.token)

	return b.base.RoundTrip(r2)
}

func (s *MCPSuite) readOnlyToken() string {
	s.T().Helper()

	if s.roToken != "" {
		return s.roToken
	}

	redirectURI := "http://127.0.0.1:41996/cb"
	client := s.registerClient("ReadOnly Shared Client", redirectURI, "none")

	v, c := pkce("ro-shared")
	code := s.authorizeAndGetCode(client.ClientID, redirectURI, c, "mcp:read", "st-ro-shared")
	st, pair := s.exchangeCode(client.ClientID, redirectURI, code, v)
	s.Require().Equal(http.StatusOK, st)

	s.roToken = pair.AccessToken

	return s.roToken
}

func (s *MCPSuite) callTool(token, name string, args map[string]any) *mcp.CallToolResult {
	s.T().Helper()

	client := mcp.NewClient(&mcp.Implementation{Name: "apitest-mcp", Version: "1.0.0"}, nil)
	tr := &mcp.StreamableClientTransport{
		Endpoint: s.server.BaseURL() + "/mcp",
		HTTPClient: &http.Client{
			Transport: bearerRoundTripper{
				base:  http.DefaultTransport,
				token: token,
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

func decodeToolResult[T any](s *MCPSuite, res *mcp.CallToolResult) T {
	s.T().Helper()
	s.Require().False(res.IsError, "unexpected tool error: %+v", res.Content)
	s.Require().NotEmpty(res.Content)

	tc, ok := res.Content[0].(*mcp.TextContent)
	s.Require().True(ok, "expected TextContent")

	var out T
	s.Require().NoError(json.Unmarshal([]byte(tc.Text), &out))

	return out
}
