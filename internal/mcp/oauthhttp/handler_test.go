package oauthhttp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/postlog/subgen/internal/entity"
	oauthsvc "github.com/postlog/subgen/internal/service/oauth"
)

func buildOAuthServiceMock(ctrl *gomock.Controller, setup func(m *MockoauthService)) *MockoauthService {
	m := NewMockoauthService(ctrl)
	if setup != nil {
		setup(m)
	}

	return m
}

func TestClientIP(t *testing.T) {
	t.Parallel()

	trusted := parseTrustedProxies([]string{"127.0.0.1/32", "10.0.0.0/8"})

	t.Run("untrusted_peer_ignores_xff", func(t *testing.T) {
		t.Parallel()

		r := httptest.NewRequest(http.MethodPost, "/oauth/token", nil)
		r.RemoteAddr = "203.0.113.5:54321"
		r.Header.Set("X-Forwarded-For", "198.51.100.9")

		assert.Equal(t, "203.0.113.5", clientIP(r, trusted))
	})

	t.Run("trusted_peer_uses_rightmost_untrusted_xff", func(t *testing.T) {
		t.Parallel()

		r := httptest.NewRequest(http.MethodPost, "/oauth/token", nil)
		r.RemoteAddr = "127.0.0.1:54321"
		r.Header.Set("X-Forwarded-For", "1.1.1.1, 198.51.100.9, 10.0.0.2")

		assert.Equal(t, "198.51.100.9", clientIP(r, trusted))
	})
}

func TestHandler_DiscoveryEndpoints(t *testing.T) {
	t.Parallel()

	ctrl := gomock.NewController(t)
	svc := buildOAuthServiceMock(ctrl, func(m *MockoauthService) {
		m.EXPECT().ResourceURI().Return("https://sub.example.com/mcp").AnyTimes()
		m.EXPECT().PublicBase().Return("https://sub.example.com").AnyTimes()
		m.EXPECT().SupportedScopes().Return([]string{"mcp:read", "mcp:write"}).AnyTimes()
		m.EXPECT().DCREnabled().Return(true).AnyTimes()
	})

	mux := http.NewServeMux()
	New(svc, nil).RegisterRoutes(mux)

	t.Run("protected_resource_metadata", func(t *testing.T) {
		t.Parallel()

		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/.well-known/oauth-protected-resource/mcp", nil))
		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "*", rec.Header().Get("Access-Control-Allow-Origin"))

		var body map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		assert.Equal(t, "https://sub.example.com/mcp", body["resource"])
	})

	t.Run("authorization_server_metadata", func(t *testing.T) {
		t.Parallel()

		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/.well-known/oauth-authorization-server", nil))
		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "*", rec.Header().Get("Access-Control-Allow-Origin"))
		assert.Empty(t, rec.Header().Get("Access-Control-Allow-Credentials"))

		var meta authServerMetadataResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &meta))
		assert.Equal(t, "https://sub.example.com", meta.Issuer)
		assert.Equal(t, "https://sub.example.com/oauth/authorize", meta.AuthorizationEndpoint)
		assert.Equal(t, "https://sub.example.com/oauth/token", meta.TokenEndpoint)
		assert.Equal(t, "https://sub.example.com/oauth/register", meta.RegistrationEndpoint)
		assert.Equal(t, "https://sub.example.com/oauth/revoke", meta.RevocationEndpoint)
		assert.Equal(t, []string{"S256"}, meta.CodeChallengeMethodsSupported)
	})
}

func TestHandler_Authorize(t *testing.T) {
	t.Parallel()

	val := oauthsvc.ValidatedAuthorize{
		Client: entity.OAuthClient{
			ClientID:   "cid-1",
			ClientName: "Claude <script>",
		},
		RedirectURI:     "http://127.0.0.1:9999/cb",
		CodeChallenge:   "challenge",
		Resource:        "https://sub.example.com/mcp",
		RequestedScope:  "mcp:read mcp:write",
		AvailableScopes: []entity.MCPScope{entity.MCPScopeRead, entity.MCPScopeWrite},
		State:           "st-1",
	}

	t.Run("get_renders_escaped_consent_with_security_headers", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		svc := buildOAuthServiceMock(ctrl, func(m *MockoauthService) {
			m.EXPECT().ValidateAuthorizeRequest(gomock.Any(), gomock.Any()).Return(val, nil)
			m.EXPECT().MakeCSRF(gomock.Any()).Return("nonce-1", "1700000600.sig", nil)
			m.EXPECT().PublicBase().Return("https://sub.example.com").AnyTimes()
		})

		h := New(svc, nil)
		rec := httptest.NewRecorder()
		h.handleAuthorize(rec, httptest.NewRequest(http.MethodGet, "/oauth/authorize?client_id=cid-1", nil))

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "DENY", rec.Header().Get("X-Frame-Options"))
		assert.Equal(t, "no-referrer", rec.Header().Get("Referrer-Policy"))
		assert.Contains(t, rec.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'")
		assert.Empty(t, rec.Header().Get("Access-Control-Allow-Origin"))
		assert.Contains(t, rec.Body.String(), "Claude &lt;script&gt;")
		assert.NotContains(t, rec.Body.String(), "Claude <script>")
		// Only mcp:read is checked by default.
		assert.Contains(t, rec.Body.String(), `value="mcp:read" checked`)
		assert.NotContains(t, rec.Body.String(), `value="mcp:write" checked`)
		require.Len(t, rec.Result().Cookies(), 1)
		assert.Equal(t, csrfCookieName, rec.Result().Cookies()[0].Name)
		assert.True(t, rec.Result().Cookies()[0].HttpOnly)
		assert.True(t, rec.Result().Cookies()[0].Secure)
		assert.Equal(t, http.SameSiteStrictMode, rec.Result().Cookies()[0].SameSite)
	})

	t.Run("invalid_redirect_returns_400_no_redirect", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		svc := buildOAuthServiceMock(ctrl, func(m *MockoauthService) {
			m.EXPECT().ValidateAuthorizeRequest(gomock.Any(), gomock.Any()).Return(oauthsvc.ValidatedAuthorize{}, entity.ErrOAuthInvalidRedirect)
		})

		h := New(svc, nil)
		rec := httptest.NewRecorder()
		h.handleAuthorize(rec, httptest.NewRequest(http.MethodGet, "/oauth/authorize?client_id=cid-1&redirect_uri=https://evil.example/cb", nil))
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Empty(t, rec.Header().Get("Location"))
	})

	t.Run("post_csrf_mismatch_returns_403", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		svc := buildOAuthServiceMock(ctrl, func(m *MockoauthService) {
			m.EXPECT().PublicBase().Return("https://sub.example.com").AnyTimes()
			m.EXPECT().ValidateAuthorizeRequest(gomock.Any(), gomock.Any()).Return(val, nil)
			m.EXPECT().VerifyCSRF("wrong", "tok", gomock.Any()).Return(entity.ErrOAuthInvalidCSRF)
		})

		form := url.Values{
			"client_id":  {"cid-1"},
			"csrf_token": {"tok"},
		}
		req := httptest.NewRequest(http.MethodPost, "/oauth/authorize", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: csrfCookieName, Value: "wrong"})

		h := New(svc, nil)
		rec := httptest.NewRecorder()
		h.handleAuthorize(rec, req)
		assert.Equal(t, http.StatusForbidden, rec.Code)
	})

	t.Run("post_approve_redirects_with_code_and_iss", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		svc := buildOAuthServiceMock(ctrl, func(m *MockoauthService) {
			m.EXPECT().PublicBase().Return("https://sub.example.com").AnyTimes()
			m.EXPECT().ValidateAuthorizeRequest(gomock.Any(), gomock.Any()).Return(val, nil)
			m.EXPECT().VerifyCSRF("nonce-1", "tok", gomock.Any()).Return(nil)
			m.EXPECT().IssueCode(gomock.Any(), gomock.Any()).Return("auth-code-123", nil)
		})

		form := url.Values{
			"client_id":   {"cid-1"},
			"csrf_token":  {"tok"},
			"action":      {"approve"},
			"username":    {"admin"},
			"password":    {"pw"},
			"grant_scope": {"mcp:read"},
		}
		req := httptest.NewRequest(http.MethodPost, "/oauth/authorize", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: csrfCookieName, Value: "nonce-1"})

		h := New(svc, nil)
		rec := httptest.NewRecorder()
		h.handleAuthorize(rec, req)
		require.Equal(t, http.StatusFound, rec.Code)

		loc, err := url.Parse(rec.Header().Get("Location"))
		require.NoError(t, err)
		assert.Equal(t, "auth-code-123", loc.Query().Get("code"))
		assert.Equal(t, "st-1", loc.Query().Get("state"))
		assert.Equal(t, "https://sub.example.com", loc.Query().Get("iss"))
	})
}

func TestHandler_Token_And_Revoke(t *testing.T) {
	t.Parallel()

	t.Run("token_exchange_ok", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		svc := buildOAuthServiceMock(ctrl, func(m *MockoauthService) {
			m.EXPECT().ExchangeCode(gomock.Any(), gomock.Any()).Return(entity.OAuthTokenPair{
				AccessToken:  "sgat_tok",
				RefreshToken: "sgrt_ref",
				TokenType:    "Bearer",
				ExpiresIn:    3600,
				Scope:        "mcp:read",
			}, "fam-1", nil)
		})

		form := url.Values{
			"grant_type":    {"authorization_code"},
			"client_id":     {"cid-1"},
			"code":          {"c1"},
			"redirect_uri":  {"http://127.0.0.1:9999/cb"},
			"code_verifier": {"verifier"},
		}
		req := httptest.NewRequest(http.MethodPost, "/oauth/token", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

		rec := httptest.NewRecorder()
		New(svc, nil).handleToken(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
		assert.Equal(t, "*", rec.Header().Get("Access-Control-Allow-Origin"))
		assert.Empty(t, rec.Header().Get("Access-Control-Allow-Credentials"))
	})

	t.Run("revoke_ok", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		svc := buildOAuthServiceMock(ctrl, func(m *MockoauthService) {
			m.EXPECT().Revoke(gomock.Any(), gomock.Any()).Return(nil)
		})

		form := url.Values{
			"client_id": {"cid-1"},
			"token":     {"sgrt_ref"},
		}
		req := httptest.NewRequest(http.MethodPost, "/oauth/revoke", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

		rec := httptest.NewRecorder()
		New(svc, nil).handleRevoke(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code)
	})
}
