// Package oauth implements subgen's built-in OAuth 2.1 Authorization Server (PKCE S256,
// RFC 7591 DCR, RFC 8707 resource indicator, RFC 7009 revocation, refresh token rotation
// with reuse detection) and Bearer token verification (OAuth access tokens + optional
// static SUBGEN_MCP_TOKEN).
package oauth

import (
	"context"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/modelcontextprotocol/go-sdk/auth"

	"github.com/postlog/subgen/internal/entity"
)

const (
	accessTokenTTLSec  = 3600
	refreshTokenTTLSec = 30 * 24 * 3600
	familyMaxTTLSec    = 90 * 24 * 3600
	authCodeTTLSec     = 60
	csrfTokenTTLSec    = 10 * 60
	defaultFailDelay   = 300 * time.Millisecond

	accessTokenPrefix = "sgat_"
	refreshPrefix     = "sgrt_"
	clientIDPrefix    = "mcp_"
	familyIDPrefix    = "fam_"

	maxRedirectURIs = 20
	maxClientName   = 100
)

// Params holds the primitive bootstrap values used to build the OAuth service.
type Params struct {
	PublicBase      string
	SigningSecret   string
	AdminUser       string
	AdminPassword   string
	StaticToken     string
	MaxScope        entity.MCPScope
	DCREnabled      bool
	PreClientID     string
	PreClientSecret string
	PreRedirectURIs []string
}

// Service implements OAuth 2.1 issuance, rotation, revocation, and Bearer verification.
type Service struct {
	repo          oauthRepo
	publicBase    string
	resourceURI   string
	accessKey     []byte
	csrfKey       []byte
	credEpoch     string
	adminUser     string
	adminPassword string
	staticToken   string
	maxScope      entity.MCPScope
	dcrEnabled    bool
	preClient     *entity.OAuthClient
	now           func() time.Time
	failDelay     time.Duration
}

// New constructs an OAuth Service, deriving independent HKDF subkeys and computing the
// credential epoch bound to (adminUser, adminPassword).
func New(repo oauthRepo, p Params) (*Service, error) {
	secret := []byte(p.SigningSecret)
	if len(secret) == 0 {
		return nil, errors.New("oauth: signing secret is required")
	}

	accessKey, err := hkdf.Key(sha256.New, secret, nil, "subgen-oauth-access-v1", 32)
	if err != nil {
		return nil, fmt.Errorf("oauth hkdf access: %w", err)
	}

	csrfKey, err := hkdf.Key(sha256.New, secret, nil, "subgen-oauth-csrf-v1", 32)
	if err != nil {
		return nil, fmt.Errorf("oauth hkdf csrf: %w", err)
	}

	epochKey, err := hkdf.Key(sha256.New, secret, nil, "subgen-oauth-cred-epoch-v1", 32)
	if err != nil {
		return nil, fmt.Errorf("oauth hkdf epoch: %w", err)
	}

	mac := hmac.New(sha256.New, epochKey)
	_, _ = mac.Write([]byte(p.AdminUser))
	_, _ = mac.Write([]byte{0})
	_, _ = mac.Write([]byte(p.AdminPassword))
	credEpoch := hex.EncodeToString(mac.Sum(nil)[:16])

	maxScope := p.MaxScope
	if !maxScope.Valid() {
		maxScope = entity.MCPScopeAdmin
	}

	base := canonicalBase(p.PublicBase)

	svc := &Service{
		repo:          repo,
		publicBase:    base,
		resourceURI:   base + "/mcp",
		accessKey:     accessKey,
		csrfKey:       csrfKey,
		credEpoch:     credEpoch,
		adminUser:     p.AdminUser,
		adminPassword: p.AdminPassword,
		staticToken:   p.StaticToken,
		maxScope:      maxScope,
		dcrEnabled:    p.DCREnabled,
		now:           time.Now,
		failDelay:     defaultFailDelay,
	}

	if p.PreClientID != "" {
		uris := make([]string, 0, len(p.PreRedirectURIs))
		for _, u := range p.PreRedirectURIs {
			u = strings.TrimSpace(u)
			if u != "" {
				uris = append(uris, u)
			}
		}

		svc.preClient = &entity.OAuthClient{
			ClientID:                p.PreClientID,
			ClientSecretHash:        sha256Hex(p.PreClientSecret),
			ClientName:              "Pre-registered MCP Client",
			RedirectURIs:            uris,
			TokenEndpointAuthMethod: "client_secret_basic",
			PreRegistered:           true,
		}
	}

	return svc, nil
}

// PublicBase returns the canonical base URL without a trailing slash.
func (s *Service) PublicBase() string { return s.publicBase }

// ResourceURI returns the canonical RFC 8707 resource URI (<publicBase>/mcp).
func (s *Service) ResourceURI() string { return s.resourceURI }

// MaxScope returns the configured scope ceiling.
func (s *Service) MaxScope() entity.MCPScope { return s.maxScope }

// DCREnabled reports whether Dynamic Client Registration is enabled.
func (s *Service) DCREnabled() bool { return s.dcrEnabled }

// SupportedScopes returns all scopes up to the configured ceiling.
func (s *Service) SupportedScopes() []string { return entity.ExpandMCPScopes(s.maxScope) }

// EnsurePreRegistered upserts the optional static pre-registered client into SQLite so
// foreign keys from codes and tokens succeed immediately.
func (s *Service) EnsurePreRegistered(ctx context.Context) error {
	if s.preClient == nil {
		return nil
	}

	now := s.now().Unix()
	c := *s.preClient
	c.CreatedAt = now
	c.LastUsedAt = now

	return s.repo.UpsertClient(ctx, c)
}

// RegisterClientRequest is the input for RFC 7591 Dynamic Client Registration.
type RegisterClientRequest struct {
	ClientName              string
	RedirectURIs            []string
	TokenEndpointAuthMethod string
}

// RegisteredClient is returned by RegisterClient; ClientSecret is populated only for
// confidential clients on creation and never stored in plaintext.
type RegisteredClient struct {
	ClientID                string
	ClientSecret            string
	ClientName              string
	RedirectURIs            []string
	TokenEndpointAuthMethod string
	ClientIDIssuedAt        int64
}

// RegisterClient validates and registers a new dynamic OAuth client (RFC 7591).
func (s *Service) RegisterClient(ctx context.Context, req RegisterClientRequest) (RegisteredClient, error) {
	if !s.dcrEnabled {
		return RegisteredClient{}, entity.ErrOAuthDCRDisabled
	}

	if len(req.RedirectURIs) == 0 || len(req.RedirectURIs) > maxRedirectURIs {
		return RegisteredClient{}, entity.ErrOAuthInvalidRedirect
	}

	uris := make([]string, 0, len(req.RedirectURIs))
	seen := make(map[string]bool, len(req.RedirectURIs))

	for _, raw := range req.RedirectURIs {
		u := strings.TrimSpace(raw)
		if !ValidateRedirectURI(u) {
			return RegisteredClient{}, entity.ErrOAuthInvalidRedirect
		}

		if !seen[u] {
			seen[u] = true
			uris = append(uris, u)
		}
	}

	authMethod := strings.TrimSpace(req.TokenEndpointAuthMethod)
	if authMethod == "" {
		authMethod = "none"
	}

	switch authMethod {
	case "none", "client_secret_post", "client_secret_basic":
	default:
		return RegisteredClient{}, entity.ErrOAuthInvalidRequest
	}

	clientID, err := randomPrefixed(clientIDPrefix, 18)
	if err != nil {
		return RegisteredClient{}, fmt.Errorf("oauth.RegisterClient id: %w", err)
	}

	if s.preClient != nil && clientID == s.preClient.ClientID {
		return RegisteredClient{}, entity.ErrOAuthInvalidClient
	}

	var plainSecret, secretHash string
	if authMethod != "none" {
		plainSecret, err = randomBase64URL(32)
		if err != nil {
			return RegisteredClient{}, fmt.Errorf("oauth.RegisterClient secret: %w", err)
		}

		secretHash = sha256Hex(plainSecret)
	}

	name := SanitizeClientName(req.ClientName)
	now := s.now().Unix()

	client := entity.OAuthClient{
		ClientID:                clientID,
		ClientSecretHash:        secretHash,
		ClientName:              name,
		RedirectURIs:            uris,
		TokenEndpointAuthMethod: authMethod,
		CreatedAt:               now,
	}

	if err := s.repo.CreateClient(ctx, client, now); err != nil {
		return RegisteredClient{}, err
	}

	return RegisteredClient{
		ClientID:                clientID,
		ClientSecret:            plainSecret,
		ClientName:              name,
		RedirectURIs:            uris,
		TokenEndpointAuthMethod: authMethod,
		ClientIDIssuedAt:        now,
	}, nil
}

// AuthorizeRequest holds incoming GET/POST parameters for /oauth/authorize.
type AuthorizeRequest struct {
	ClientID            string
	RedirectURI         string
	ResponseType        string
	CodeChallenge       string
	CodeChallengeMethod string
	Resource            string
	Scope               string
	State               string
}

// ValidatedAuthorize is the verified state passed to the consent page renderer or IssueCode.
type ValidatedAuthorize struct {
	Client          entity.OAuthClient
	RedirectURI     string
	CodeChallenge   string
	Resource        string
	RequestedScope  string
	AvailableScopes []entity.MCPScope
	State           string
}

// ValidateAuthorizeRequest validates /oauth/authorize parameters. ClientID and exact
// RedirectURI are validated first so callers never redirect errors to untrusted URIs.
func (s *Service) ValidateAuthorizeRequest(ctx context.Context, req AuthorizeRequest) (ValidatedAuthorize, error) {
	if req.ClientID == "" {
		return ValidatedAuthorize{}, entity.ErrOAuthInvalidClient
	}

	client, err := s.resolveClient(ctx, req.ClientID)
	if err != nil {
		return ValidatedAuthorize{}, err
	}

	if req.RedirectURI == "" || !slices.Contains(client.RedirectURIs, req.RedirectURI) {
		return ValidatedAuthorize{}, entity.ErrOAuthInvalidRedirect
	}

	if req.ResponseType != "code" {
		return ValidatedAuthorize{}, entity.ErrOAuthInvalidRequest
	}

	if req.CodeChallengeMethod != "S256" {
		return ValidatedAuthorize{}, entity.ErrOAuthUnsupportedMethod
	}

	if !validCodeChallenge(req.CodeChallenge) {
		return ValidatedAuthorize{}, entity.ErrOAuthInvalidRequest
	}

	resource := s.resourceURI

	if strings.TrimSpace(req.Resource) != "" {
		cand := canonicalResource(req.Resource)
		if cand != s.resourceURI {
			return ValidatedAuthorize{}, entity.ErrOAuthInvalidResource
		}

		resource = cand
	}

	available, err := s.availableScopesForRequest(req.Scope)
	if err != nil {
		return ValidatedAuthorize{}, err
	}

	return ValidatedAuthorize{
		Client:          *client,
		RedirectURI:     req.RedirectURI,
		CodeChallenge:   req.CodeChallenge,
		Resource:        resource,
		RequestedScope:  strings.TrimSpace(req.Scope),
		AvailableScopes: available,
		State:           req.State,
	}, nil
}

// CSRFBinding binds a Double-Submit CSRF token to all security-relevant authorization params.
type CSRFBinding struct {
	ClientID       string
	RedirectURI    string
	CodeChallenge  string
	Resource       string
	RequestedScope string
	State          string
}

// MakeCSRF mints a random Double-Submit cookie nonce and an HKDF-HMAC token bound to b.
func (s *Service) MakeCSRF(b CSRFBinding) (cookieNonce, formToken string, err error) {
	nonce, err := randomBase64URL(24)
	if err != nil {
		return "", "", fmt.Errorf("oauth.MakeCSRF: %w", err)
	}

	exp := s.now().Unix() + csrfTokenTTLSec
	sig := s.signCSRF(nonce, b, exp)

	return nonce, fmt.Sprintf("%d.%s", exp, sig), nil
}

// VerifyCSRF checks that cookieNonce and formToken are valid, unexpired, and bound to b.
func (s *Service) VerifyCSRF(cookieNonce, formToken string, b CSRFBinding) error {
	if cookieNonce == "" || formToken == "" {
		return entity.ErrOAuthInvalidCSRF
	}

	expStr, sigHex, ok := strings.Cut(formToken, ".")
	if !ok || expStr == "" || sigHex == "" {
		return entity.ErrOAuthInvalidCSRF
	}

	exp, err := strconv.ParseInt(expStr, 10, 64)
	if err != nil || s.now().Unix() > exp {
		return entity.ErrOAuthInvalidCSRF
	}

	expected := s.signCSRF(cookieNonce, b, exp)
	if subtle.ConstantTimeCompare([]byte(sigHex), []byte(expected)) != 1 {
		return entity.ErrOAuthInvalidCSRF
	}

	return nil
}

func (s *Service) signCSRF(nonce string, b CSRFBinding, exp int64) string {
	mac := hmac.New(sha256.New, s.csrfKey)
	for _, part := range []string{
		nonce,
		b.ClientID,
		b.RedirectURI,
		b.CodeChallenge,
		b.Resource,
		b.RequestedScope,
		b.State,
		strconv.FormatInt(exp, 10),
	} {
		_, _ = mac.Write([]byte(strconv.Itoa(len(part))))
		_, _ = mac.Write([]byte{':'})
		_, _ = mac.Write([]byte(part))
		_, _ = mac.Write([]byte{'|'})
	}

	return hex.EncodeToString(mac.Sum(nil))
}

// IssueCodeRequest carries the validated authorization state, admin credentials, and
// operator-selected scopes from the consent form submission.
type IssueCodeRequest struct {
	Validated     ValidatedAuthorize
	Username      string
	Password      string
	GrantedScopes []entity.MCPScope
}

// IssueCode verifies admin credentials, validates granted scopes against the configured
// ceiling, and persists a single-use 60-second authorization code.
func (s *Service) IssueCode(ctx context.Context, req IssueCodeRequest) (string, error) {
	userMatch := subtle.ConstantTimeCompare([]byte(req.Username), []byte(s.adminUser)) == 1
	passMatch := subtle.ConstantTimeCompare([]byte(req.Password), []byte(s.adminPassword)) == 1

	if !userMatch || !passMatch {
		if s.failDelay > 0 {
			timer := time.NewTimer(s.failDelay)
			defer timer.Stop()

			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-timer.C:
			}
		}

		return "", entity.ErrOAuthUnauthorized
	}

	scopeStr, err := s.normalizeGrantedScopes(req.GrantedScopes)
	if err != nil {
		return "", err
	}

	if req.Validated.Client.PreRegistered {
		if err := s.EnsurePreRegistered(ctx); err != nil {
			return "", err
		}
	}

	rawCode, err := randomBase64URL(32)
	if err != nil {
		return "", fmt.Errorf("oauth.IssueCode random: %w", err)
	}

	now := s.now().Unix()
	code := entity.OAuthCode{
		CodeHash:      sha256Hex(rawCode),
		ClientID:      req.Validated.Client.ClientID,
		RedirectURI:   req.Validated.RedirectURI,
		CodeChallenge: req.Validated.CodeChallenge,
		Resource:      req.Validated.Resource,
		Scope:         scopeStr,
		ExpiresAt:     now + authCodeTTLSec,
	}

	if err := s.repo.CreateCode(ctx, code); err != nil {
		return "", err
	}

	return rawCode, nil
}

// ClientAuth carries client credentials extracted from HTTP Basic or form body.
type ClientAuth struct {
	ClientID     string
	ClientSecret string
	UsedBasic    bool
}

// ExchangeCodeRequest holds /oauth/token parameters for grant_type=authorization_code.
type ExchangeCodeRequest struct {
	Auth         ClientAuth
	Code         string
	RedirectURI  string
	CodeVerifier string
	Resource     string
}

// ExchangeCode verifies client authentication, consumes the authorization code, checks
// PKCE S256 and resource binding, and mints a signed access token + rotating refresh token.
func (s *Service) ExchangeCode(ctx context.Context, req ExchangeCodeRequest) (entity.OAuthTokenPair, string, error) {
	client, err := s.authenticateClient(ctx, req.Auth)
	if err != nil {
		return entity.OAuthTokenPair{}, "", err
	}

	if req.Code == "" || !validCodeVerifier(req.CodeVerifier) {
		return entity.OAuthTokenPair{}, "", entity.ErrOAuthInvalidGrant
	}

	familyID, err := randomPrefixed(familyIDPrefix, 16)
	if err != nil {
		return entity.OAuthTokenPair{}, "", fmt.Errorf("oauth.ExchangeCode family: %w", err)
	}

	now := s.now().Unix()

	code, err := s.repo.ConsumeCode(ctx, sha256Hex(req.Code), familyID, now)
	if err != nil {
		return entity.OAuthTokenPair{}, "", err
	}

	if code.ClientID != client.ClientID || code.RedirectURI != req.RedirectURI {
		return entity.OAuthTokenPair{}, "", entity.ErrOAuthInvalidGrant
	}

	if strings.TrimSpace(req.Resource) != "" && canonicalResource(req.Resource) != code.Resource {
		return entity.OAuthTokenPair{}, "", entity.ErrOAuthInvalidResource
	}

	if !verifyPKCES256(req.CodeVerifier, code.CodeChallenge) {
		return entity.OAuthTokenPair{}, "", entity.ErrOAuthInvalidGrant
	}

	refreshRaw, err := randomPrefixed(refreshPrefix, 32)
	if err != nil {
		return entity.OAuthTokenPair{}, "", fmt.Errorf("oauth.ExchangeCode refresh: %w", err)
	}

	refreshRow := entity.OAuthRefreshToken{
		TokenHash:       sha256Hex(refreshRaw),
		FamilyID:        familyID,
		ClientID:        client.ClientID,
		CredEpoch:       s.credEpoch,
		Resource:        code.Resource,
		Scope:           code.Scope,
		ExpiresAt:       now + refreshTokenTTLSec,
		FamilyExpiresAt: now + familyMaxTTLSec,
		CreatedAt:       now,
	}

	if err := s.repo.CreateToken(ctx, refreshRow, now); err != nil {
		return entity.OAuthTokenPair{}, "", err
	}

	accessToken, err := s.signAccessToken(accessClaims{
		Sub:       "admin",
		ClientID:  client.ClientID,
		FamilyID:  familyID,
		Aud:       code.Resource,
		Scope:     code.Scope,
		CredEpoch: s.credEpoch,
		Iat:       now,
		Exp:       now + accessTokenTTLSec,
	})
	if err != nil {
		return entity.OAuthTokenPair{}, "", fmt.Errorf("oauth.ExchangeCode sign: %w", err)
	}

	return entity.OAuthTokenPair{
		AccessToken:  accessToken,
		RefreshToken: refreshRaw,
		TokenType:    "Bearer",
		ExpiresIn:    accessTokenTTLSec,
		Scope:        code.Scope,
	}, familyID, nil
}

// RefreshRequest holds /oauth/token parameters for grant_type=refresh_token.
type RefreshRequest struct {
	Auth         ClientAuth
	RefreshToken string
	Scope        string
	Resource     string
}

// Refresh rotates an active refresh token and issues a fresh access + refresh token pair.
func (s *Service) Refresh(ctx context.Context, req RefreshRequest) (entity.OAuthTokenPair, string, error) {
	client, err := s.authenticateClient(ctx, req.Auth)
	if err != nil {
		return entity.OAuthTokenPair{}, "", err
	}

	if req.RefreshToken == "" {
		return entity.OAuthTokenPair{}, "", entity.ErrOAuthInvalidGrant
	}

	if strings.TrimSpace(req.Resource) != "" && canonicalResource(req.Resource) != s.resourceURI {
		return entity.OAuthTokenPair{}, "", entity.ErrOAuthInvalidResource
	}

	var scopeOverride string

	if strings.TrimSpace(req.Scope) != "" {
		parsed, err := entity.ParseMCPScopes(req.Scope)
		if err != nil {
			return entity.OAuthTokenPair{}, "", err
		}

		scopeOverride, err = s.normalizeGrantedScopes(parsed)
		if err != nil {
			return entity.OAuthTokenPair{}, "", err
		}
	}

	newRefresh, err := randomPrefixed(refreshPrefix, 32)
	if err != nil {
		return entity.OAuthTokenPair{}, "", fmt.Errorf("oauth.Refresh random: %w", err)
	}

	now := s.now().Unix()

	rotated, err := s.repo.RotateToken(
		ctx,
		client.ClientID,
		sha256Hex(req.RefreshToken),
		sha256Hex(newRefresh),
		s.credEpoch,
		scopeOverride,
		now+refreshTokenTTLSec,
		now,
	)
	if err != nil {
		return entity.OAuthTokenPair{}, "", err
	}

	accessToken, err := s.signAccessToken(accessClaims{
		Sub:       "admin",
		ClientID:  client.ClientID,
		FamilyID:  rotated.FamilyID,
		Aud:       rotated.Resource,
		Scope:     rotated.Scope,
		CredEpoch: s.credEpoch,
		Iat:       now,
		Exp:       now + accessTokenTTLSec,
	})
	if err != nil {
		return entity.OAuthTokenPair{}, "", fmt.Errorf("oauth.Refresh sign: %w", err)
	}

	return entity.OAuthTokenPair{
		AccessToken:  accessToken,
		RefreshToken: newRefresh,
		TokenType:    "Bearer",
		ExpiresIn:    accessTokenTTLSec,
		Scope:        rotated.Scope,
	}, rotated.FamilyID, nil
}

// RevokeRequest holds RFC 7009 /oauth/revoke parameters.
type RevokeRequest struct {
	Auth  ClientAuth
	Token string
}

// Revoke authenticates the client and revokes the token's entire session family (accepts
// either a refresh token or a signed access token). Per RFC 7009, unknown tokens succeed.
func (s *Service) Revoke(ctx context.Context, req RevokeRequest) error {
	client, err := s.authenticateClient(ctx, req.Auth)
	if err != nil {
		return err
	}

	if req.Token == "" {
		return nil
	}

	now := s.now().Unix()

	if strings.HasPrefix(req.Token, accessTokenPrefix) {
		claims, err := s.parseAccessToken(req.Token)
		if err == nil && claims.ClientID == client.ClientID {
			return s.repo.RevokeFamilyForClient(ctx, client.ClientID, claims.FamilyID, now)
		}

		return nil
	}

	return s.repo.RevokeByTokenHash(ctx, client.ClientID, sha256Hex(req.Token), now)
}

// VerifyBearer implements mcp/auth.TokenVerifier. It accepts either the optional static
// SUBGEN_MCP_TOKEN (constant-time compared) or a signed OAuth 2.1 access token whose
// rotation family and credential epoch are still active.
func (s *Service) VerifyBearer(ctx context.Context, tok string, _ *http.Request) (*auth.TokenInfo, error) {
	if tok == "" {
		return nil, fmt.Errorf("%w: empty token", auth.ErrInvalidToken)
	}

	now := s.now()

	if s.staticToken != "" && subtle.ConstantTimeCompare([]byte(tok), []byte(s.staticToken)) == 1 {
		return &auth.TokenInfo{
			Scopes:     entity.ExpandMCPScopes(s.maxScope),
			Expiration: now.Add(time.Hour),
			UserID:     "admin",
			Extra: map[string]any{
				"auth_method": "static_token",
			},
		}, nil
	}

	claims, err := s.parseAccessToken(tok)
	if err != nil {
		return nil, fmt.Errorf("%w: signature", auth.ErrInvalidToken)
	}

	nowUnix := now.Unix()
	if claims.Exp <= nowUnix {
		return nil, fmt.Errorf("%w: expired", auth.ErrInvalidToken)
	}

	if claims.Aud != s.resourceURI {
		return nil, fmt.Errorf("%w: audience mismatch", auth.ErrInvalidToken)
	}

	if subtle.ConstantTimeCompare([]byte(claims.CredEpoch), []byte(s.credEpoch)) != 1 {
		return nil, fmt.Errorf("%w: credentials rotated", auth.ErrInvalidToken)
	}

	parsedScopes, err := entity.ParseMCPScopes(claims.Scope)
	if err != nil || len(parsedScopes) == 0 {
		return nil, fmt.Errorf("%w: invalid scope", auth.ErrInvalidToken)
	}

	active, err := s.repo.FamilyActive(ctx, claims.FamilyID, s.credEpoch, nowUnix)
	if err != nil {
		return nil, fmt.Errorf("oauth.VerifyBearer family check: %w", err)
	}

	if !active {
		return nil, fmt.Errorf("%w: session inactive", auth.ErrInvalidToken)
	}

	effectiveScopes := make([]string, 0, len(parsedScopes))
	for _, sc := range parsedScopes {
		if s.maxScope.Satisfies(sc) {
			effectiveScopes = append(effectiveScopes, sc.String())
		}
	}

	if len(effectiveScopes) == 0 {
		return nil, fmt.Errorf("%w: scope capped", auth.ErrInvalidToken)
	}

	return &auth.TokenInfo{
		Scopes:     effectiveScopes,
		Expiration: time.Unix(claims.Exp, 0),
		UserID:     claims.Sub,
		Extra: map[string]any{
			"auth_method": "oauth",
			"client_id":   claims.ClientID,
			"family_id":   claims.FamilyID,
		},
	}, nil
}

// ListSessions returns all active OAuth sessions valid under the current credential epoch.
func (s *Service) ListSessions(ctx context.Context) ([]entity.OAuthSession, error) {
	return s.repo.ListActiveSessions(ctx, s.credEpoch, s.now().Unix())
}

// RevokeSession revokes one session family by familyID.
func (s *Service) RevokeSession(ctx context.Context, familyID string) error {
	if strings.TrimSpace(familyID) == "" {
		return entity.ErrOAuthSessionNotFound
	}

	return s.repo.RevokeFamily(ctx, strings.TrimSpace(familyID), s.now().Unix())
}

// RevokeAllSessions revokes every active OAuth session.
func (s *Service) RevokeAllSessions(ctx context.Context) (int64, error) {
	return s.repo.RevokeAll(ctx, s.now().Unix())
}

// GC removes expired codes, stale tokens, and expired unused DCR clients.
func (s *Service) GC(ctx context.Context) error {
	return s.repo.GC(ctx, s.now().Unix())
}

// ---- helpers ----------------------------------------------------------------

type accessClaims struct {
	Sub       string `json:"sub"`
	ClientID  string `json:"cid"`
	FamilyID  string `json:"fid"`
	Aud       string `json:"aud"`
	Scope     string `json:"scp"`
	CredEpoch string `json:"ep"`
	Iat       int64  `json:"iat"`
	Exp       int64  `json:"exp"`
}

func (s *Service) signAccessToken(c accessClaims) (string, error) {
	payload, err := json.Marshal(c)
	if err != nil {
		return "", err
	}

	encoded := base64.RawURLEncoding.EncodeToString(payload)
	mac := hmac.New(sha256.New, s.accessKey)
	_, _ = mac.Write([]byte(encoded))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))

	return accessTokenPrefix + encoded + "." + sig, nil
}

func (s *Service) parseAccessToken(raw string) (accessClaims, error) {
	body, ok := strings.CutPrefix(raw, accessTokenPrefix)
	if !ok {
		return accessClaims{}, errors.New("missing prefix")
	}

	encoded, sig, ok := strings.Cut(body, ".")
	if !ok || encoded == "" || sig == "" {
		return accessClaims{}, errors.New("malformed token")
	}

	mac := hmac.New(sha256.New, s.accessKey)
	_, _ = mac.Write([]byte(encoded))
	expected := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))

	if subtle.ConstantTimeCompare([]byte(sig), []byte(expected)) != 1 {
		return accessClaims{}, errors.New("bad signature")
	}

	payload, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return accessClaims{}, err
	}

	var claims accessClaims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return accessClaims{}, err
	}

	if claims.Sub == "" || claims.ClientID == "" || claims.FamilyID == "" {
		return accessClaims{}, errors.New("incomplete claims")
	}

	return claims, nil
}

func (s *Service) resolveClient(ctx context.Context, clientID string) (*entity.OAuthClient, error) {
	if s.preClient != nil && clientID == s.preClient.ClientID {
		cp := *s.preClient
		return &cp, nil
	}

	return s.repo.GetClient(ctx, clientID)
}

func (s *Service) authenticateClient(ctx context.Context, a ClientAuth) (*entity.OAuthClient, error) {
	if a.ClientID == "" {
		return nil, entity.ErrOAuthInvalidClient
	}

	client, err := s.resolveClient(ctx, a.ClientID)
	if err != nil {
		return nil, err
	}

	switch client.TokenEndpointAuthMethod {
	case "none":
		return client, nil
	case "client_secret_basic", "client_secret_post":
		if a.ClientSecret == "" {
			return nil, entity.ErrOAuthInvalidClient
		}

		// Non-pre-registered confidential clients must match their registered method;
		// pre-registered clients accept both Basic and Post for maximum connector compat.
		if !client.PreRegistered {
			if client.TokenEndpointAuthMethod == "client_secret_basic" && !a.UsedBasic {
				return nil, entity.ErrOAuthInvalidClient
			}

			if client.TokenEndpointAuthMethod == "client_secret_post" && a.UsedBasic {
				return nil, entity.ErrOAuthInvalidClient
			}
		}

		gotHash := sha256Hex(a.ClientSecret)
		if subtle.ConstantTimeCompare([]byte(gotHash), []byte(client.ClientSecretHash)) != 1 {
			return nil, entity.ErrOAuthInvalidClient
		}

		return client, nil
	default:
		return nil, entity.ErrOAuthInvalidClient
	}
}

func (s *Service) availableScopesForRequest(rawScope string) ([]entity.MCPScope, error) {
	ceiling := entity.ExpandMCPScopes(s.maxScope)

	parsed, err := entity.ParseMCPScopes(rawScope)
	if err != nil {
		return nil, err
	}

	// Empty scope request exposes all scopes up to ceiling on the consent screen
	// (with only mcp:read pre-checked in the UI).
	if len(parsed) == 0 {
		out := make([]entity.MCPScope, 0, len(ceiling))
		for _, sc := range ceiling {
			out = append(out, entity.MCPScope(sc))
		}

		return out, nil
	}

	maxRequested := entity.MCPScopeRead
	for _, sc := range parsed {
		if sc.Rank() > maxRequested.Rank() {
			maxRequested = sc
		}
	}

	if maxRequested.Rank() > s.maxScope.Rank() {
		maxRequested = s.maxScope
	}

	expanded := entity.ExpandMCPScopes(maxRequested)
	out := make([]entity.MCPScope, 0, len(expanded))

	for _, sc := range expanded {
		out = append(out, entity.MCPScope(sc))
	}

	return out, nil
}

func (s *Service) normalizeGrantedScopes(granted []entity.MCPScope) (string, error) {
	if len(granted) == 0 {
		return "", entity.ErrOAuthInvalidScope
	}

	highest := entity.MCPScope("")

	for _, sc := range granted {
		if !sc.Valid() || !s.maxScope.Satisfies(sc) {
			return "", entity.ErrOAuthInvalidScope
		}

		if sc.Rank() > highest.Rank() {
			highest = sc
		}
	}

	return strings.Join(entity.ExpandMCPScopes(highest), " "), nil
}

// ValidateRedirectURI enforces RFC 9700 redirect URI hygiene: https with a valid non-private
// host, or exact loopback http (localhost, 127.0.0.1, ::1) for local CLI clients. Userinfo,
// fragments, and wildcards are always rejected.
func ValidateRedirectURI(raw string) bool {
	if raw == "" || strings.Contains(raw, "*") {
		return false
	}

	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Fragment != "" || u.Host == "" {
		return false
	}

	host := strings.ToLower(u.Hostname())
	if host == "" {
		return false
	}

	isLoopback := host == "localhost" || host == "127.0.0.1" || host == "::1"

	switch strings.ToLower(u.Scheme) {
	case "http":
		return isLoopback
	case "https":
		if isLoopback {
			return true
		}

		if ip, err := netip.ParseAddr(host); err == nil {
			ip = ip.Unmap()
			if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
				ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() ||
				isCGNAT(ip) {
				return false
			}
		}

		return true
	default:
		return false
	}
}

func isCGNAT(ip netip.Addr) bool {
	cgnat := netip.MustParsePrefix("100.64.0.0/10")
	return ip.Is4() && cgnat.Contains(ip)
}

// SanitizeClientName strips control and Unicode format (including BiDi override) runes
// and caps the display name at 100 runes.
func SanitizeClientName(raw string) string {
	var b strings.Builder

	count := 0

	for _, r := range strings.TrimSpace(raw) {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			continue
		}

		b.WriteRune(r)

		count++
		if count >= maxClientName {
			break
		}
	}

	name := strings.TrimSpace(b.String())
	if name == "" {
		return "MCP Client"
	}

	return name
}

func canonicalBase(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return strings.TrimRight(strings.TrimSpace(raw), "/")
	}

	u.Scheme = strings.ToLower(u.Scheme)
	u.Host = normalizeHostPort(u.Scheme, u.Host)
	u.RawQuery = ""
	u.Fragment = ""

	return strings.TrimRight(u.String(), "/")
}

func canonicalResource(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme == "" || u.Host == "" || u.Fragment != "" {
		return ""
	}

	u.Scheme = strings.ToLower(u.Scheme)
	u.Host = normalizeHostPort(u.Scheme, u.Host)
	u.Path = strings.TrimRight(u.Path, "/")

	return u.String()
}

func normalizeHostPort(scheme, host string) string {
	h := strings.ToLower(host)
	if scheme == "https" && strings.HasSuffix(h, ":443") {
		return strings.TrimSuffix(h, ":443")
	}

	if scheme == "http" && strings.HasSuffix(h, ":80") {
		return strings.TrimSuffix(h, ":80")
	}

	return h
}

func validCodeChallenge(s string) bool {
	if len(s) < 43 || len(s) > 128 {
		return false
	}

	for i := range len(s) {
		c := s[i]

		isAlphaNum := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
		if !isAlphaNum && c != '-' && c != '_' {
			return false
		}
	}

	return true
}

func validCodeVerifier(s string) bool {
	if len(s) < 43 || len(s) > 128 {
		return false
	}

	for i := range len(s) {
		c := s[i]

		isAlphaNum := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
		if !isAlphaNum && c != '-' && c != '.' && c != '_' && c != '~' {
			return false
		}
	}

	return true
}

func verifyPKCES256(verifier, challenge string) bool {
	sum := sha256.Sum256([]byte(verifier))
	got := base64.RawURLEncoding.EncodeToString(sum[:])

	return subtle.ConstantTimeCompare([]byte(got), []byte(challenge)) == 1
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func randomBase64URL(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}

	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func randomPrefixed(prefix string, n int) (string, error) {
	s, err := randomBase64URL(n)
	if err != nil {
		return "", err
	}

	return prefix + s, nil
}
