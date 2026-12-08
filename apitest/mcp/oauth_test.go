//go:build apitest

package mcp_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/postlog/subgen/apitest/api"
)

var csrfInputRe = regexp.MustCompile(`name="csrf_token"\s+value="([^"]+)"`)

type dcrResp struct {
	ClientID     string   `json:"client_id"`
	ClientSecret string   `json:"client_secret"`
	RedirectURIs []string `json:"redirect_uris"`
}

type tokenResp struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
	Scope        string `json:"scope"`
}

func (s *MCPSuite) registerClient(name, redirectURI, authMethod string) dcrResp {
	s.T().Helper()

	body, err := json.Marshal(map[string]any{
		"client_name":                name,
		"redirect_uris":              []string{redirectURI},
		"token_endpoint_auth_method": authMethod,
	})
	s.Require().NoError(err)

	resp, err := s.http.Post(s.server.BaseURL()+"/oauth/register", "application/json", bytes.NewReader(body))
	s.Require().NoError(err)

	defer resp.Body.Close()

	s.Require().Equal(http.StatusCreated, resp.StatusCode)

	var out dcrResp
	s.Require().NoError(json.NewDecoder(resp.Body).Decode(&out))
	s.Require().NotEmpty(out.ClientID)

	return out
}

func (s *MCPSuite) authorizeAndGetCode(clientID, redirectURI, challenge, scope, state string) string {
	s.T().Helper()

	q := url.Values{
		"client_id":             {clientID},
		"redirect_uri":          {redirectURI},
		"response_type":         {"code"},
		"code_challenge":        {challenge},
		"code_challenge_method": {"S256"},
		"resource":              {s.server.BaseURL() + "/mcp"},
		"scope":                 {scope},
		"state":                 {state},
	}

	getResp, err := s.http.Get(s.server.BaseURL() + "/oauth/authorize?" + q.Encode())
	s.Require().NoError(err)

	defer getResp.Body.Close()

	s.Require().Equal(http.StatusOK, getResp.StatusCode)
	s.Equal("DENY", getResp.Header.Get("X-Frame-Options"))
	s.Equal("no-referrer", getResp.Header.Get("Referrer-Policy"))

	htmlBytes, err := io.ReadAll(getResp.Body)
	s.Require().NoError(err)

	m := csrfInputRe.FindSubmatch(htmlBytes)
	s.Require().Len(m, 2, "consent page must contain csrf_token")
	csrfToken := string(m[1])

	var csrfCookie *http.Cookie

	for _, c := range getResp.Cookies() {
		if c.Name == "subgen_oauth_csrf" {
			csrfCookie = c
		}
	}

	s.Require().NotNil(csrfCookie, "consent GET must set Double-Submit CSRF cookie")

	form := url.Values{
		"client_id":             {clientID},
		"redirect_uri":          {redirectURI},
		"response_type":         {"code"},
		"code_challenge":        {challenge},
		"code_challenge_method": {"S256"},
		"resource":              {s.server.BaseURL() + "/mcp"},
		"scope":                 {scope},
		"state":                 {state},
		"csrf_token":            {csrfToken},
		"username":              {api.AdminUser},
		"password":              {api.AdminPass},
		"action":                {"approve"},
	}
	for _, sc := range strings.Fields(scope) {
		form.Add("grant_scope", sc)
	}

	postReq, err := http.NewRequest(http.MethodPost, s.server.BaseURL()+"/oauth/authorize", strings.NewReader(form.Encode()))
	s.Require().NoError(err)
	postReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	postReq.AddCookie(csrfCookie)

	postResp, err := s.http.Do(postReq)
	s.Require().NoError(err)

	defer postResp.Body.Close()

	s.Require().Equal(http.StatusFound, postResp.StatusCode)

	loc, err := url.Parse(postResp.Header.Get("Location"))
	s.Require().NoError(err)
	s.Equal(state, loc.Query().Get("state"))
	s.Equal(s.server.BaseURL(), loc.Query().Get("iss"))
	code := loc.Query().Get("code")
	s.Require().NotEmpty(code)

	return code
}

func (s *MCPSuite) exchangeCode(clientID, redirectURI, code, verifier string) (int, tokenResp) {
	s.T().Helper()

	form := url.Values{
		"grant_type":    {"authorization_code"},
		"client_id":     {clientID},
		"redirect_uri":  {redirectURI},
		"code":          {code},
		"code_verifier": {verifier},
		"resource":      {s.server.BaseURL() + "/mcp"},
	}

	resp, err := s.http.Post(s.server.BaseURL()+"/oauth/token", "application/x-www-form-urlencoded", strings.NewReader(form.Encode()))
	s.Require().NoError(err)

	defer resp.Body.Close()

	var out tokenResp

	_ = json.NewDecoder(resp.Body).Decode(&out)

	return resp.StatusCode, out
}

func (s *MCPSuite) refreshToken(clientID, refresh string) (int, tokenResp) {
	s.T().Helper()

	form := url.Values{
		"grant_type":    {"refresh_token"},
		"client_id":     {clientID},
		"refresh_token": {refresh},
	}

	resp, err := s.http.Post(s.server.BaseURL()+"/oauth/token", "application/x-www-form-urlencoded", strings.NewReader(form.Encode()))
	s.Require().NoError(err)

	defer resp.Body.Close()

	var out tokenResp

	_ = json.NewDecoder(resp.Body).Decode(&out)

	return resp.StatusCode, out
}

func pkce(seed string) (verifier, challenge string) {
	verifier = seed + "-0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	sum := sha256.Sum256([]byte(verifier))
	challenge = base64.RawURLEncoding.EncodeToString(sum[:])

	return verifier, challenge
}

func (s *MCPSuite) TestDiscovery_And_HTTPGuards() {
	// 1. Unauthenticated /mcp returns 401 with RFC 9728 WWW-Authenticate header.
	resp, err := s.http.Post(s.server.BaseURL()+"/mcp", "application/json", strings.NewReader(`{}`))
	s.Require().NoError(err)

	_ = resp.Body.Close()
	s.Equal(http.StatusUnauthorized, resp.StatusCode)
	s.Contains(resp.Header.Get("WWW-Authenticate"), "/.well-known/oauth-protected-resource/mcp")

	// 2. Protected resource metadata.
	prmResp, err := s.http.Get(s.server.BaseURL() + "/.well-known/oauth-protected-resource/mcp")
	s.Require().NoError(err)

	defer prmResp.Body.Close()

	s.Equal(http.StatusOK, prmResp.StatusCode)

	var prm map[string]any
	s.Require().NoError(json.NewDecoder(prmResp.Body).Decode(&prm))
	s.Equal(s.server.BaseURL()+"/mcp", prm["resource"])

	// 3. Authorization server metadata.
	asmResp, err := s.http.Get(s.server.BaseURL() + "/.well-known/oauth-authorization-server")
	s.Require().NoError(err)

	defer asmResp.Body.Close()

	s.Equal(http.StatusOK, asmResp.StatusCode)

	var asm map[string]any
	s.Require().NoError(json.NewDecoder(asmResp.Body).Decode(&asm))
	s.Equal(s.server.BaseURL(), asm["issuer"])
	s.Equal(s.server.BaseURL()+"/oauth/register", asm["registration_endpoint"])

	// 4. Disallowed Origin rejected with 403.
	badOriginReq, err := http.NewRequest(http.MethodPost, s.server.BaseURL()+"/mcp", strings.NewReader(`{}`))
	s.Require().NoError(err)
	badOriginReq.Header.Set("Origin", "https://evil.example")
	badOriginReq.Header.Set("Authorization", "Bearer "+testStaticMCPToken)

	badOriginResp, err := s.http.Do(badOriginReq)
	s.Require().NoError(err)

	_ = badOriginResp.Body.Close()
	s.Equal(http.StatusForbidden, badOriginResp.StatusCode)

	// 5. GET /mcp returns 405 in stateless mode.
	getReq, err := http.NewRequest(http.MethodGet, s.server.BaseURL()+"/mcp", nil)
	s.Require().NoError(err)
	getReq.Header.Set("Authorization", "Bearer "+testStaticMCPToken)

	getResp, err := s.http.Do(getReq)
	s.Require().NoError(err)

	_ = getResp.Body.Close()
	s.Equal(http.StatusMethodNotAllowed, getResp.StatusCode)
}

func (s *MCPSuite) TestStaticBearer_GetStatus() {
	res := s.callTool(testStaticMCPToken, "subgen_get_status", nil)

	out := decodeToolResult[struct {
		Status         string   `json:"status"`
		PublicBase     string   `json:"public_base"`
		SupportedKinds []string `json:"supported_kinds"`
		LastMigration  string   `json:"last_migration"`
	}](s, res)

	s.Equal("ok", out.Status)
	s.Equal(s.server.BaseURL(), out.PublicBase)
	s.Contains(out.SupportedKinds, "mihomo")
	s.Equal("0026-group-member-default.sql", out.LastMigration)
}

func (s *MCPSuite) TestOAuthFlow_Rotation_ReuseDetection_CodeReplay_And_AdminRevoke() {
	redirectURI := "http://127.0.0.1:41999/callback"
	client := s.registerClient("Claude Code E2E", redirectURI, "none")

	// Flow 1: full DCR -> authorize -> exchange -> subgen_get_status -> refresh -> reuse detection.
	v1, c1 := pkce("flow1")
	code1 := s.authorizeAndGetCode(client.ClientID, redirectURI, c1, "mcp:read", "st-1")
	st, pair1 := s.exchangeCode(client.ClientID, redirectURI, code1, v1)
	s.Require().Equal(http.StatusOK, st)
	s.Require().NotEmpty(pair1.AccessToken)
	s.Require().NotEmpty(pair1.RefreshToken)

	// Access token calls subgen_get_status successfully.
	res := s.callTool(pair1.AccessToken, "subgen_get_status", nil)
	s.False(res.IsError)

	// Rotate refresh token.
	st, pair2 := s.refreshToken(client.ClientID, pair1.RefreshToken)
	s.Require().Equal(http.StatusOK, st)
	s.NotEqual(pair1.RefreshToken, pair2.RefreshToken)

	// Reuse old refresh token -> rejected AND revokes entire family (pair2 becomes 401!).
	st, _ = s.refreshToken(client.ClientID, pair1.RefreshToken)
	s.Equal(http.StatusBadRequest, st)

	checkReq, err := http.NewRequest(http.MethodPost, s.server.BaseURL()+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
	s.Require().NoError(err)
	checkReq.Header.Set("Content-Type", "application/json")
	checkReq.Header.Set("Authorization", "Bearer "+pair2.AccessToken)

	checkResp, err := s.http.Do(checkReq)
	s.Require().NoError(err)

	_ = checkResp.Body.Close()
	s.Equal(http.StatusUnauthorized, checkResp.StatusCode)

	// Flow 2: authorization code replay revokes the issued token family.
	v2, c2 := pkce("flow2")
	code2 := s.authorizeAndGetCode(client.ClientID, redirectURI, c2, "mcp:read", "st-2")
	st, pairA := s.exchangeCode(client.ClientID, redirectURI, code2, v2)
	s.Require().Equal(http.StatusOK, st)

	// Replaying code2 fails and revokes pairA's family.
	st, _ = s.exchangeCode(client.ClientID, redirectURI, code2, v2)
	s.Equal(http.StatusBadRequest, st)

	replayCheck, err := http.NewRequest(http.MethodPost, s.server.BaseURL()+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
	s.Require().NoError(err)
	replayCheck.Header.Set("Content-Type", "application/json")
	replayCheck.Header.Set("Authorization", "Bearer "+pairA.AccessToken)

	replayResp, err := s.http.Do(replayCheck)
	s.Require().NoError(err)

	_ = replayResp.Body.Close()
	s.Equal(http.StatusUnauthorized, replayResp.StatusCode)

	// Flow 3: list and revoke active session via Admin API.
	v3, c3 := pkce("flow3")
	code3 := s.authorizeAndGetCode(client.ClientID, redirectURI, c3, "mcp:read", "st-3")
	st, pairB := s.exchangeCode(client.ClientID, redirectURI, code3, v3)
	s.Require().Equal(http.StatusOK, st)

	sessResp, err := s.admin.Get("/admin/api/mcp/sessions")
	s.Require().NoError(err)
	s.Require().Equal(http.StatusOK, sessResp.Status)

	var sessionsResp struct {
		Sessions []struct {
			FamilyID   string `json:"familyId"`
			ClientID   string `json:"clientId"`
			ClientName string `json:"clientName"`
			Scope      string `json:"scope"`
		} `json:"sessions"`
	}
	s.Require().NoError(json.Unmarshal(sessResp.Body, &sessionsResp))

	var targetFamilyID string

	for _, sess := range sessionsResp.Sessions {
		if sess.ClientID == client.ClientID {
			targetFamilyID = sess.FamilyID
			s.Equal("Claude Code E2E", sess.ClientName)
		}
	}

	s.Require().NotEmpty(targetFamilyID, "expected active session for Claude Code E2E")

	revokePayload, err := json.Marshal(map[string]any{"familyId": targetFamilyID})
	s.Require().NoError(err)

	revokeResp, err := s.admin.PostRaw("/admin/api/mcp/sessions/revoke", "application/json", revokePayload)
	s.Require().NoError(err)
	s.Require().Equal(http.StatusOK, revokeResp.Status)

	// Revoked access token is immediately rejected with 401.
	revokedReq, err := http.NewRequest(http.MethodPost, s.server.BaseURL()+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
	s.Require().NoError(err)
	revokedReq.Header.Set("Content-Type", "application/json")
	revokedReq.Header.Set("Authorization", "Bearer "+pairB.AccessToken)

	revokedResp, err := s.http.Do(revokedReq)
	s.Require().NoError(err)

	_ = revokedResp.Body.Close()
	s.Equal(http.StatusUnauthorized, revokedResp.StatusCode)
}

func TestMCPDisabledByDefault(t *testing.T) {
	srv := api.StartServer(t)

	resp, err := http.Post(srv.BaseURL()+"/mcp", "application/json", strings.NewReader(`{}`))
	require.NoError(t, err)

	_ = resp.Body.Close()
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)

	metaResp, err := http.Get(srv.BaseURL() + "/.well-known/oauth-authorization-server")
	require.NoError(t, err)

	_ = metaResp.Body.Close()
	assert.Equal(t, http.StatusNotFound, metaResp.StatusCode)
}
