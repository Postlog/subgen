package oauth

import (
	"crypto/sha256"
	"encoding/base64"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/postlog/subgen/internal/entity"
)

func buildOAuthRepoMock(ctrl *gomock.Controller, setup func(m *MockoauthRepo)) *MockoauthRepo {
	m := NewMockoauthRepo(ctrl)
	if setup != nil {
		setup(m)
	}

	return m
}

func newTestService(t *testing.T, repo oauthRepo, mutate func(p *Params)) *Service {
	t.Helper()

	p := Params{
		PublicBase:      "https://sub.example.com/",
		SigningSecret:   "signing-secret-material-at-least-32-bytes",
		AdminUser:       "admin",
		AdminPassword:   "s3cret-pass",
		StaticToken:     "0123456789abcdef0123456789abcdef",
		MaxScope:        entity.MCPScopeAdmin,
		DCREnabled:      true,
		PreClientID:     "pre-client",
		PreClientSecret: "pre-secret",
		PreRedirectURIs: []string{"https://gemini.google.com/callback"},
	}
	if mutate != nil {
		mutate(&p)
	}

	svc, err := New(repo, p)
	require.NoError(t, err)

	svc.now = func() time.Time { return time.Unix(1_700_000_000, 0) }
	svc.failDelay = 0

	return svc
}

func pkcePair() (verifier, challenge string) {
	verifier = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-._~"
	sum := sha256.Sum256([]byte(verifier))
	challenge = base64.RawURLEncoding.EncodeToString(sum[:])

	return verifier, challenge
}

func TestValidateRedirectURI(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		uri  string
		want bool
	}{
		{name: "https_public", uri: "https://gemini.google.com/cb", want: true},
		{name: "http_localhost", uri: "http://localhost:8080/cb", want: true},
		{name: "http_127_0_0_1", uri: "http://127.0.0.1:4242/cb", want: true},
		{name: "http_ipv6_loopback", uri: "http://[::1]:4242/cb", want: true},
		{name: "http_remote_rejected", uri: "http://example.com/cb", want: false},
		{name: "https_private_ip_rejected", uri: "https://10.0.0.1/cb", want: false},
		{name: "https_metadata_ip_rejected", uri: "https://169.254.169.254/cb", want: false},
		{name: "https_cgnat_rejected", uri: "https://100.64.0.1/cb", want: false},
		{name: "userinfo_rejected", uri: "https://user:pass@example.com/cb", want: false},
		{name: "fragment_rejected", uri: "https://example.com/cb#frag", want: false},
		{name: "wildcard_rejected", uri: "https://*.example.com/cb", want: false},
		{name: "javascript_scheme_rejected", uri: "javascript:alert(1)", want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, ValidateRedirectURI(tc.uri))
		})
	}
}

func TestSanitizeClientName(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "MCP Client", SanitizeClientName("  \x00\u202e  "))
	assert.Equal(t, "Claude Code", SanitizeClientName("Claude\n\r\u202e Code"))
	assert.Len(t, []rune(SanitizeClientName(string(make([]rune, 200)))), 10) // NULs stripped -> default
}

func TestService_RegisterClient(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		dcr       bool
		req       RegisterClientRequest
		setupRepo func(m *MockoauthRepo)
		wantErr   error
		wantSec   bool
	}{
		{
			name: "public_client",
			dcr:  true,
			req: RegisterClientRequest{
				ClientName:   "Claude Code",
				RedirectURIs: []string{"http://127.0.0.1:9999/cb"},
			},
			setupRepo: func(m *MockoauthRepo) {
				m.EXPECT().CreateClient(gomock.Any(), gomock.Any(), int64(1_700_000_000)).Return(nil)
			},
		},
		{
			name: "confidential_client",
			dcr:  true,
			req: RegisterClientRequest{
				ClientName:              "Gemini",
				RedirectURIs:            []string{"https://gemini.google.com/cb"},
				TokenEndpointAuthMethod: "client_secret_basic",
			},
			setupRepo: func(m *MockoauthRepo) {
				m.EXPECT().CreateClient(gomock.Any(), gomock.Any(), int64(1_700_000_000)).DoAndReturn(
					func(_ any, c entity.OAuthClient, _ int64) error {
						assert.NotEmpty(t, c.ClientSecretHash)
						return nil
					},
				)
			},
			wantSec: true,
		},
		{
			name:    "dcr_disabled",
			dcr:     false,
			req:     RegisterClientRequest{RedirectURIs: []string{"https://example.com/cb"}},
			wantErr: entity.ErrOAuthDCRDisabled,
		},
		{
			name:    "invalid_redirect_uri",
			dcr:     true,
			req:     RegisterClientRequest{RedirectURIs: []string{"http://evil.example/cb"}},
			wantErr: entity.ErrOAuthInvalidRedirect,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ctrl := gomock.NewController(t)
			repo := buildOAuthRepoMock(ctrl, tc.setupRepo)
			svc := newTestService(t, repo, func(p *Params) { p.DCREnabled = tc.dcr })

			got, err := svc.RegisterClient(t.Context(), tc.req)
			if tc.wantErr != nil {
				assert.ErrorIs(t, err, tc.wantErr)
				return
			}

			require.NoError(t, err)
			assert.NotEmpty(t, got.ClientID)

			if tc.wantSec {
				assert.NotEmpty(t, got.ClientSecret)
			} else {
				assert.Empty(t, got.ClientSecret)
			}
		})
	}
}

func TestService_ValidateAuthorizeRequest(t *testing.T) {
	t.Parallel()

	_, challenge := pkcePair()

	cases := []struct {
		name      string
		req       AuthorizeRequest
		maxScope  entity.MCPScope
		setupRepo func(m *MockoauthRepo)
		wantErr   error
		wantAvail []entity.MCPScope
	}{
		{
			name: "pre_registered_valid",
			req: AuthorizeRequest{
				ClientID:            "pre-client",
				RedirectURI:         "https://gemini.google.com/callback",
				ResponseType:        "code",
				CodeChallenge:       challenge,
				CodeChallengeMethod: "S256",
				Resource:            "https://sub.example.com/mcp/",
				Scope:               "mcp:read mcp:write",
			},
			maxScope:  entity.MCPScopeAdmin,
			wantAvail: []entity.MCPScope{entity.MCPScopeRead, entity.MCPScopeWrite},
		},
		{
			name: "scope_capped_by_max_scope",
			req: AuthorizeRequest{
				ClientID:            "pre-client",
				RedirectURI:         "https://gemini.google.com/callback",
				ResponseType:        "code",
				CodeChallenge:       challenge,
				CodeChallengeMethod: "S256",
				Scope:               "mcp:admin",
			},
			maxScope:  entity.MCPScopeWrite,
			wantAvail: []entity.MCPScope{entity.MCPScopeRead, entity.MCPScopeWrite},
		},
		{
			name: "redirect_uri_mismatch",
			req: AuthorizeRequest{
				ClientID:            "pre-client",
				RedirectURI:         "https://evil.example/callback",
				ResponseType:        "code",
				CodeChallenge:       challenge,
				CodeChallengeMethod: "S256",
			},
			maxScope: entity.MCPScopeAdmin,
			wantErr:  entity.ErrOAuthInvalidRedirect,
		},
		{
			name: "plain_pkce_rejected",
			req: AuthorizeRequest{
				ClientID:            "pre-client",
				RedirectURI:         "https://gemini.google.com/callback",
				ResponseType:        "code",
				CodeChallenge:       challenge,
				CodeChallengeMethod: "plain",
			},
			maxScope: entity.MCPScopeAdmin,
			wantErr:  entity.ErrOAuthUnsupportedMethod,
		},
		{
			name: "foreign_resource_rejected",
			req: AuthorizeRequest{
				ClientID:            "pre-client",
				RedirectURI:         "https://gemini.google.com/callback",
				ResponseType:        "code",
				CodeChallenge:       challenge,
				CodeChallengeMethod: "S256",
				Resource:            "https://other.example/mcp",
			},
			maxScope: entity.MCPScopeAdmin,
			wantErr:  entity.ErrOAuthInvalidResource,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ctrl := gomock.NewController(t)
			repo := buildOAuthRepoMock(ctrl, tc.setupRepo)
			svc := newTestService(t, repo, func(p *Params) { p.MaxScope = tc.maxScope })

			got, err := svc.ValidateAuthorizeRequest(t.Context(), tc.req)
			if tc.wantErr != nil {
				assert.ErrorIs(t, err, tc.wantErr)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tc.wantAvail, got.AvailableScopes)
			assert.Equal(t, "https://sub.example.com/mcp", got.Resource)
		})
	}
}

func TestService_CSRF(t *testing.T) {
	t.Parallel()

	ctrl := gomock.NewController(t)
	svc := newTestService(t, buildOAuthRepoMock(ctrl, nil), nil)
	binding := CSRFBinding{
		ClientID:       "cid-1",
		RedirectURI:    "https://example.com/cb",
		CodeChallenge:  "chal",
		Resource:       "https://sub.example.com/mcp",
		RequestedScope: "mcp:read",
		State:          "st-1",
	}

	nonce, tok, err := svc.MakeCSRF(binding)
	require.NoError(t, err)
	assert.NoError(t, svc.VerifyCSRF(nonce, tok, binding))

	// Tampered parameter fails verification.
	tampered := binding
	tampered.State = "st-2"
	assert.ErrorIs(t, svc.VerifyCSRF(nonce, tok, tampered), entity.ErrOAuthInvalidCSRF)

	// Missing cookie nonce fails verification.
	assert.ErrorIs(t, svc.VerifyCSRF("", tok, binding), entity.ErrOAuthInvalidCSRF)

	// Expired token fails verification.
	svc.now = func() time.Time { return time.Unix(1_700_000_000+csrfTokenTTLSec+1, 0) }
	assert.ErrorIs(t, svc.VerifyCSRF(nonce, tok, binding), entity.ErrOAuthInvalidCSRF)
}

func TestService_ExchangeCode_And_VerifyBearer(t *testing.T) {
	t.Parallel()

	verifier, challenge := pkcePair()

	t.Run("static_bearer_token", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		svc := newTestService(t, buildOAuthRepoMock(ctrl, nil), func(p *Params) {
			p.MaxScope = entity.MCPScopeWrite
		})

		info, err := svc.VerifyBearer(t.Context(), "0123456789abcdef0123456789abcdef", nil)
		require.NoError(t, err)
		assert.Equal(t, []string{"mcp:read", "mcp:write"}, info.Scopes)
		assert.Equal(t, "static_token", info.Extra["auth_method"])
	})

	t.Run("oauth_code_exchange_and_verify", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)

		var storedFamily string

		repo := buildOAuthRepoMock(ctrl, func(m *MockoauthRepo) {
			m.EXPECT().ConsumeCode(gomock.Any(), sha256Hex("raw-code"), gomock.Any(), int64(1_700_000_000)).
				DoAndReturn(func(_ any, _, fam string, _ int64) (*entity.OAuthCode, error) {
					storedFamily = fam

					return &entity.OAuthCode{
						ClientID:      "pre-client",
						RedirectURI:   "https://gemini.google.com/callback",
						CodeChallenge: challenge,
						Resource:      "https://sub.example.com/mcp",
						Scope:         "mcp:read mcp:write",
						FamilyID:      fam,
					}, nil
				})
			m.EXPECT().CreateToken(gomock.Any(), gomock.Any(), int64(1_700_000_000)).Return(nil)
			m.EXPECT().FamilyActive(gomock.Any(), gomock.Any(), gomock.Any(), int64(1_700_000_000)).Return(true, nil)
		})

		svc := newTestService(t, repo, nil)

		pair, fam, err := svc.ExchangeCode(t.Context(), ExchangeCodeRequest{
			Auth:         ClientAuth{ClientID: "pre-client", ClientSecret: "pre-secret", UsedBasic: true},
			Code:         "raw-code",
			RedirectURI:  "https://gemini.google.com/callback",
			CodeVerifier: verifier,
			Resource:     "https://sub.example.com/mcp",
		})
		require.NoError(t, err)
		assert.Equal(t, storedFamily, fam)
		assert.Equal(t, "Bearer", pair.TokenType)
		assert.NotEmpty(t, pair.AccessToken)
		assert.NotEmpty(t, pair.RefreshToken)

		info, err := svc.VerifyBearer(t.Context(), pair.AccessToken, nil)
		require.NoError(t, err)
		assert.Equal(t, []string{"mcp:read", "mcp:write"}, info.Scopes)
		assert.Equal(t, "oauth", info.Extra["auth_method"])
		assert.Equal(t, "pre-client", info.Extra["client_id"])
		assert.Equal(t, fam, info.Extra["family_id"])
	})

	t.Run("admin_password_change_invalidates_access_token", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		repo := buildOAuthRepoMock(ctrl, nil)
		svcOld := newTestService(t, repo, func(p *Params) { p.AdminPassword = "old-password" })
		svcNew := newTestService(t, repo, func(p *Params) { p.AdminPassword = "new-password" })

		tok, err := svcOld.signAccessToken(accessClaims{
			Sub:       "admin",
			ClientID:  "pre-client",
			FamilyID:  "fam-1",
			Aud:       svcOld.resourceURI,
			Scope:     "mcp:read",
			CredEpoch: svcOld.credEpoch,
			Iat:       1_700_000_000,
			Exp:       1_700_003_600,
		})
		require.NoError(t, err)

		_, err = svcNew.VerifyBearer(t.Context(), tok, nil)
		assert.ErrorIs(t, err, auth.ErrInvalidToken)
	})
}
