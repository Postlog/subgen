// Package oauthhttp exposes the HTTP endpoints for subgen's built-in OAuth 2.1
// Authorization Server (/.well-known/*, /oauth/{register,authorize,token,revoke})
// with strict CORS/CSP headers, Double-Submit CSRF, and per-IP/global rate limiting.
package oauthhttp

import (
	"embed"
	"encoding/json"
	"errors"
	"html/template"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/oauthex"

	"github.com/postlog/subgen/internal/entity"
	oauthsvc "github.com/postlog/subgen/internal/service/oauth"
)

//go:embed consent.html
var consentFS embed.FS

var consentTmpl = template.Must(template.ParseFS(consentFS, "consent.html"))

const (
	csrfCookieName   = "subgen_oauth_csrf"
	maxRegisterBytes = 64 << 10
	maxFormBytes     = 16 << 10
)

// Handler serves OAuth 2.1 discovery, DCR, consent, token, and revocation HTTP endpoints.
type Handler struct {
	svc             oauthService
	trustedProxies  []netip.Prefix
	authorizeLimit  *tokenBucket
	registerIPLimit *tokenBucket
	registerGlobal  *tokenBucket
	tokenLimit      *tokenBucket
	revokeLimit     *tokenBucket
}

// New constructs the OAuth HTTP handler with per-endpoint rate limiters.
func New(svc oauthService, trustedProxies []string) *Handler {
	return &Handler{
		svc:             svc,
		trustedProxies:  parseTrustedProxies(trustedProxies),
		authorizeLimit:  newTokenBucket(5, time.Minute),
		registerIPLimit: newTokenBucket(20, time.Hour),
		registerGlobal:  newTokenBucket(60, time.Hour),
		tokenLimit:      newTokenBucket(20, time.Minute),
		revokeLimit:     newTokenBucket(20, time.Minute),
	}
}

// RegisterRoutes mounts OAuth 2.1 discovery and authorization endpoints on mux.
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	prm := auth.ProtectedResourceMetadataHandler(&oauthex.ProtectedResourceMetadata{
		Resource:               h.svc.ResourceURI(),
		AuthorizationServers:   []string{h.svc.PublicBase()},
		ScopesSupported:        h.svc.SupportedScopes(),
		BearerMethodsSupported: []string{"header"},
		ResourceName:           "subgen MCP",
	})

	mux.Handle("/.well-known/oauth-protected-resource", prm)
	mux.Handle("/.well-known/oauth-protected-resource/mcp", prm)
	mux.HandleFunc("/.well-known/oauth-authorization-server", h.handleAuthServerMetadata)
	mux.HandleFunc("/oauth/register", h.handleRegister)
	mux.HandleFunc("/oauth/authorize", h.handleAuthorize)
	mux.HandleFunc("/oauth/token", h.handleToken)
	mux.HandleFunc("/oauth/revoke", h.handleRevoke)
}

type authServerMetadataResponse struct {
	Issuer                                     string   `json:"issuer"`
	AuthorizationEndpoint                      string   `json:"authorization_endpoint"`
	TokenEndpoint                              string   `json:"token_endpoint"`
	RegistrationEndpoint                       string   `json:"registration_endpoint,omitempty"`
	RevocationEndpoint                         string   `json:"revocation_endpoint"`
	ScopesSupported                            []string `json:"scopes_supported"`
	ResponseTypesSupported                     []string `json:"response_types_supported"`
	GrantTypesSupported                        []string `json:"grant_types_supported"`
	TokenEndpointAuthMethodsSupported          []string `json:"token_endpoint_auth_methods_supported"`
	RevocationEndpointAuthMethodsSupported     []string `json:"revocation_endpoint_auth_methods_supported"`
	CodeChallengeMethodsSupported              []string `json:"code_challenge_methods_supported"`
	AuthorizationResponseIssParameterSupported bool     `json:"authorization_response_iss_parameter_supported"`
}

func (h *Handler) handleAuthServerMetadata(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	base := h.svc.PublicBase()
	meta := authServerMetadataResponse{
		Issuer:                                     base,
		AuthorizationEndpoint:                      base + "/oauth/authorize",
		TokenEndpoint:                              base + "/oauth/token",
		RevocationEndpoint:                         base + "/oauth/revoke",
		ScopesSupported:                            h.svc.SupportedScopes(),
		ResponseTypesSupported:                     []string{"code"},
		GrantTypesSupported:                        []string{"authorization_code", "refresh_token"},
		TokenEndpointAuthMethodsSupported:          []string{"none", "client_secret_basic", "client_secret_post"},
		RevocationEndpointAuthMethodsSupported:     []string{"none", "client_secret_basic", "client_secret_post"},
		CodeChallengeMethodsSupported:              []string{"S256"},
		AuthorizationResponseIssParameterSupported: true,
	}

	if h.svc.DCREnabled() {
		meta.RegistrationEndpoint = base + "/oauth/register"
	}

	writeJSON(w, http.StatusOK, meta)
}

type registerRequestBody struct {
	ClientName              string   `json:"client_name"`
	RedirectURIs            []string `json:"redirect_uris"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
}

type registerResponseBody struct {
	ClientID                string   `json:"client_id"`
	ClientSecret            string   `json:"client_secret,omitempty"`
	ClientName              string   `json:"client_name"`
	RedirectURIs            []string `json:"redirect_uris"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
	GrantTypes              []string `json:"grant_types"`
	ResponseTypes           []string `json:"response_types"`
	ClientIDIssuedAt        int64    `json:"client_id_issued_at"`
}

func (h *Handler) handleRegister(w http.ResponseWriter, r *http.Request) {
	setOAuthEndpointHeaders(w, "POST, OPTIONS", "Content-Type")

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	ip := clientIP(r, h.trustedProxies)
	if !h.registerIPLimit.allow(ip) || !h.registerGlobal.allow("global") {
		slog.Warn("oauth register: rate limited", "ip", ip)
		writeOAuthError(w, http.StatusTooManyRequests, "temporarily_unavailable", "Too many registration requests")

		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxRegisterBytes)

	var body registerRequestBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeOAuthError(w, http.StatusBadRequest, "invalid_client_metadata", "Invalid JSON registration payload")
		return
	}

	reg, err := h.svc.RegisterClient(r.Context(), oauthsvc.RegisterClientRequest{
		ClientName:              body.ClientName,
		RedirectURIs:            body.RedirectURIs,
		TokenEndpointAuthMethod: body.TokenEndpointAuthMethod,
	})
	if err != nil {
		switch {
		case errors.Is(err, entity.ErrOAuthDCRDisabled):
			slog.Warn("oauth register: dcr disabled", "ip", ip)
			writeOAuthError(w, http.StatusForbidden, "access_denied", "Dynamic client registration is disabled")
		case errors.Is(err, entity.ErrOAuthInvalidRedirect):
			writeOAuthError(w, http.StatusBadRequest, "invalid_redirect_uri", "One or more redirect_uris are invalid")
		case errors.Is(err, entity.ErrOAuthInvalidRequest), errors.Is(err, entity.ErrOAuthInvalidClient):
			writeOAuthError(w, http.StatusBadRequest, "invalid_client_metadata", "Invalid client metadata")
		case errors.Is(err, entity.ErrOAuthRateLimited):
			writeOAuthError(w, http.StatusTooManyRequests, "temporarily_unavailable", "Client registration capacity reached")
		default:
			slog.Error("oauth register: failed", "ip", ip, "err", err)
			writeOAuthError(w, http.StatusInternalServerError, "server_error", "Registration failed")
		}

		return
	}

	slog.Info("oauth register: client created",
		"client_id", reg.ClientID,
		"client_name", reg.ClientName,
		"auth_method", reg.TokenEndpointAuthMethod,
		"ip", ip,
	)

	writeJSON(w, http.StatusCreated, registerResponseBody{
		ClientID:                reg.ClientID,
		ClientSecret:            reg.ClientSecret,
		ClientName:              reg.ClientName,
		RedirectURIs:            reg.RedirectURIs,
		TokenEndpointAuthMethod: reg.TokenEndpointAuthMethod,
		GrantTypes:              []string{"authorization_code", "refresh_token"},
		ResponseTypes:           []string{"code"},
		ClientIDIssuedAt:        reg.ClientIDIssuedAt,
	})
}

type consentScopeOption struct {
	Value       string
	Description string
	Checked     bool
}

type consentPageData struct {
	ClientID       string
	ClientName     string
	RedirectURI    string
	CodeChallenge  string
	Resource       string
	RequestedScope string
	State          string
	CSRFToken      string
	Username       string
	Error          string
	Scopes         []consentScopeOption
}

func (h *Handler) handleAuthorize(w http.ResponseWriter, r *http.Request) {
	setAuthorizeSecurityHeaders(w)

	switch r.Method {
	case http.MethodGet:
		h.handleAuthorizeGET(w, r)
	case http.MethodPost:
		h.handleAuthorizePOST(w, r)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (h *Handler) handleAuthorizeGET(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	req := oauthsvc.AuthorizeRequest{
		ClientID:            q.Get("client_id"),
		RedirectURI:         q.Get("redirect_uri"),
		ResponseType:        q.Get("response_type"),
		CodeChallenge:       q.Get("code_challenge"),
		CodeChallengeMethod: q.Get("code_challenge_method"),
		Resource:            q.Get("resource"),
		Scope:               q.Get("scope"),
		State:               q.Get("state"),
	}

	val, err := h.svc.ValidateAuthorizeRequest(r.Context(), req)
	if err != nil {
		h.renderAuthorizeError(w, err)
		return
	}

	h.renderConsent(w, http.StatusOK, val, "", "", nil)
}

func (h *Handler) handleAuthorizePOST(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r, h.trustedProxies)
	if !h.authorizeLimit.allow(ip) {
		slog.Warn("oauth authorize: rate limited", "ip", ip)
		http.Error(w, "Too many authorization attempts, try again later.", http.StatusTooManyRequests)

		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Invalid form submission.", http.StatusBadRequest)
		return
	}

	var cookieNonce string
	if c, err := r.Cookie(csrfCookieName); err == nil {
		cookieNonce = c.Value
	}

	// Always clear the single-use Double-Submit CSRF cookie on POST.
	h.clearCSRFCookie(w)

	req := oauthsvc.AuthorizeRequest{
		ClientID:            r.PostFormValue("client_id"),
		RedirectURI:         r.PostFormValue("redirect_uri"),
		ResponseType:        r.PostFormValue("response_type"),
		CodeChallenge:       r.PostFormValue("code_challenge"),
		CodeChallengeMethod: r.PostFormValue("code_challenge_method"),
		Resource:            r.PostFormValue("resource"),
		Scope:               r.PostFormValue("scope"),
		State:               r.PostFormValue("state"),
	}

	val, err := h.svc.ValidateAuthorizeRequest(r.Context(), req)
	if err != nil {
		h.renderAuthorizeError(w, err)
		return
	}

	binding := csrfBindingFromValidated(val)
	if err := h.svc.VerifyCSRF(cookieNonce, r.PostFormValue("csrf_token"), binding); err != nil {
		slog.Warn("oauth authorize: csrf mismatch", "client_id", val.Client.ClientID, "ip", ip)
		http.Error(w, "Authorization session expired or invalid. Restart sign-in from your MCP client.", http.StatusForbidden)

		return
	}

	if r.PostFormValue("action") == "deny" {
		slog.Info("oauth authorize: denied by admin", "client_id", val.Client.ClientID, "ip", ip)
		redirectWithParams(w, r, val.RedirectURI, map[string]string{
			"error": "access_denied",
			"state": val.State,
			"iss":   h.svc.PublicBase(),
		})

		return
	}

	selected := parseFormScopes(r.PostForm["grant_scope"])
	username := r.PostFormValue("username")
	password := r.PostFormValue("password")

	code, err := h.svc.IssueCode(r.Context(), oauthsvc.IssueCodeRequest{
		Validated:     val,
		Username:      username,
		Password:      password,
		GrantedScopes: selected,
	})
	if err != nil {
		switch {
		case errors.Is(err, entity.ErrOAuthUnauthorized):
			slog.Warn("oauth authorize: invalid admin credentials", "client_id", val.Client.ClientID, "ip", ip)
			h.renderConsent(w, http.StatusUnauthorized, val, username, "Invalid username or password.", selected)
		case errors.Is(err, entity.ErrOAuthInvalidScope):
			h.renderConsent(w, http.StatusBadRequest, val, username, "Select at least one allowed scope.", selected)
		default:
			slog.Error("oauth authorize: issue code failed", "client_id", val.Client.ClientID, "ip", ip, "err", err)
			http.Error(w, "Internal error issuing authorization code.", http.StatusInternalServerError)
		}

		return
	}

	slog.Info("oauth authorize: code issued",
		"client_id", val.Client.ClientID,
		"scopes", scopeStrings(selected),
		"ip", ip,
	)

	redirectWithParams(w, r, val.RedirectURI, map[string]string{
		"code":  code,
		"state": val.State,
		"iss":   h.svc.PublicBase(),
	})
}

func (h *Handler) renderConsent(
	w http.ResponseWriter,
	status int,
	val oauthsvc.ValidatedAuthorize,
	username, errMsg string,
	selected []entity.MCPScope,
) {
	nonce, formTok, err := h.svc.MakeCSRF(csrfBindingFromValidated(val))
	if err != nil {
		slog.Error("oauth authorize: make csrf failed", "err", err)
		http.Error(w, "Internal error.", http.StatusInternalServerError)

		return
	}

	http.SetCookie(w, &http.Cookie{ //nolint:gosec // G124: Secure follows publicBase scheme so local HTTP dev works while HTTPS prod always sets Secure
		Name:     csrfCookieName,
		Value:    nonce,
		Path:     "/oauth/authorize",
		MaxAge:   600,
		HttpOnly: true,
		Secure:   strings.HasPrefix(h.svc.PublicBase(), "https://"),
		SameSite: http.SameSiteStrictMode,
	})

	selectedSet := make(map[entity.MCPScope]bool, len(selected))
	for _, sc := range selected {
		selectedSet[sc] = true
	}

	// Default checked scope is strictly least-privilege mcp:read only.
	if len(selectedSet) == 0 {
		selectedSet[entity.MCPScopeRead] = true
	}

	opts := make([]consentScopeOption, 0, len(val.AvailableScopes))
	for _, sc := range val.AvailableScopes {
		opts = append(opts, consentScopeOption{
			Value:       sc.String(),
			Description: scopeDescription(sc),
			Checked:     selectedSet[sc],
		})
	}

	data := consentPageData{
		ClientID:       val.Client.ClientID,
		ClientName:     val.Client.ClientName,
		RedirectURI:    val.RedirectURI,
		CodeChallenge:  val.CodeChallenge,
		Resource:       val.Resource,
		RequestedScope: val.RequestedScope,
		State:          val.State,
		CSRFToken:      formTok,
		Username:       username,
		Error:          errMsg,
		Scopes:         opts,
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = consentTmpl.Execute(w, data)
}

func (h *Handler) renderAuthorizeError(w http.ResponseWriter, err error) {
	msg := "Invalid OAuth authorization request."

	switch {
	case errors.Is(err, entity.ErrOAuthInvalidClient):
		msg = "Unknown or invalid OAuth client_id."
	case errors.Is(err, entity.ErrOAuthInvalidRedirect):
		msg = "Invalid or unregistered redirect_uri."
	case errors.Is(err, entity.ErrOAuthUnsupportedMethod):
		msg = "PKCE S256 (code_challenge_method=S256) is required."
	case errors.Is(err, entity.ErrOAuthInvalidResource):
		msg = "Invalid OAuth resource indicator."
	case errors.Is(err, entity.ErrOAuthInvalidScope):
		msg = "Unknown or unsupported OAuth scope."
	}

	http.Error(w, msg, http.StatusBadRequest)
}

type tokenResponseBody struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
	Scope        string `json:"scope"`
}

func (h *Handler) handleToken(w http.ResponseWriter, r *http.Request) {
	setOAuthEndpointHeaders(w, "POST, OPTIONS", "Content-Type, Authorization")

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	ip := clientIP(r, h.trustedProxies)
	if !h.tokenLimit.allow(ip) {
		slog.Warn("oauth token: rate limited", "ip", ip)
		writeOAuthError(w, http.StatusTooManyRequests, "temporarily_unavailable", "Too many token requests")

		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
	if err := r.ParseForm(); err != nil {
		writeOAuthError(w, http.StatusBadRequest, "invalid_request", "Malformed form body")
		return
	}

	clientAuth, err := extractClientAuth(r)
	if err != nil {
		writeOAuthError(w, http.StatusBadRequest, "invalid_request", "Multiple client authentication methods")
		return
	}

	grantType := r.PostFormValue("grant_type")

	var (
		pair     entity.OAuthTokenPair
		familyID string
	)

	switch grantType {
	case "authorization_code":
		pair, familyID, err = h.svc.ExchangeCode(r.Context(), oauthsvc.ExchangeCodeRequest{
			Auth:         clientAuth,
			Code:         r.PostFormValue("code"),
			RedirectURI:  r.PostFormValue("redirect_uri"),
			CodeVerifier: r.PostFormValue("code_verifier"),
			Resource:     r.PostFormValue("resource"),
		})
	case "refresh_token":
		pair, familyID, err = h.svc.Refresh(r.Context(), oauthsvc.RefreshRequest{
			Auth:         clientAuth,
			RefreshToken: r.PostFormValue("refresh_token"),
			Scope:        r.PostFormValue("scope"),
			Resource:     r.PostFormValue("resource"),
		})
	default:
		writeOAuthError(w, http.StatusBadRequest, "unsupported_grant_type", "Supported grant types: authorization_code, refresh_token")
		return
	}

	if err != nil {
		h.writeTokenError(w, clientAuth, grantType, ip, err)
		return
	}

	slog.Info("oauth token: issued",
		"grant_type", grantType,
		"client_id", clientAuth.ClientID,
		"family_id", familyID,
		"scope", pair.Scope,
		"ip", ip,
	)

	writeJSON(w, http.StatusOK, tokenResponseBody{
		AccessToken:  pair.AccessToken,
		RefreshToken: pair.RefreshToken,
		TokenType:    pair.TokenType,
		ExpiresIn:    pair.ExpiresIn,
		Scope:        pair.Scope,
	})
}

func (h *Handler) writeTokenError(w http.ResponseWriter, authInfo oauthsvc.ClientAuth, grantType, ip string, err error) {
	switch {
	case errors.Is(err, entity.ErrOAuthInvalidClient):
		slog.Warn("oauth token: invalid client", "client_id", authInfo.ClientID, "grant_type", grantType, "ip", ip)

		if authInfo.UsedBasic {
			w.Header().Set("WWW-Authenticate", `Basic realm="subgen-oauth"`)
			writeOAuthError(w, http.StatusUnauthorized, "invalid_client", "Client authentication failed")

			return
		}

		writeOAuthError(w, http.StatusBadRequest, "invalid_client", "Client authentication failed")
	case errors.Is(err, entity.ErrOAuthCodeReplay):
		slog.Warn("oauth token: authorization code replay detected, family revoked",
			"client_id", authInfo.ClientID, "ip", ip)
		writeOAuthError(w, http.StatusBadRequest, "invalid_grant", "Authorization code already used")
	case errors.Is(err, entity.ErrOAuthTokenReuse):
		slog.Warn("oauth token: refresh token reuse detected, family revoked",
			"client_id", authInfo.ClientID, "ip", ip)
		writeOAuthError(w, http.StatusBadRequest, "invalid_grant", "Refresh token revoked or already used")
	case errors.Is(err, entity.ErrOAuthInvalidGrant):
		slog.Warn("oauth token: invalid grant", "client_id", authInfo.ClientID, "grant_type", grantType, "ip", ip)
		writeOAuthError(w, http.StatusBadRequest, "invalid_grant", "Invalid or expired grant")
	case errors.Is(err, entity.ErrOAuthInvalidScope):
		writeOAuthError(w, http.StatusBadRequest, "invalid_scope", "Requested scope exceeds granted permissions")
	case errors.Is(err, entity.ErrOAuthInvalidResource):
		writeOAuthError(w, http.StatusBadRequest, "invalid_target", "Resource indicator does not match this server")
	default:
		slog.Error("oauth token: internal failure", "client_id", authInfo.ClientID, "grant_type", grantType, "ip", ip, "err", err)
		writeOAuthError(w, http.StatusInternalServerError, "server_error", "Token exchange failed")
	}
}

func (h *Handler) handleRevoke(w http.ResponseWriter, r *http.Request) {
	setOAuthEndpointHeaders(w, "POST, OPTIONS", "Content-Type, Authorization")

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	ip := clientIP(r, h.trustedProxies)
	if !h.revokeLimit.allow(ip) {
		slog.Warn("oauth revoke: rate limited", "ip", ip)
		writeOAuthError(w, http.StatusTooManyRequests, "temporarily_unavailable", "Too many revocation requests")

		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
	if err := r.ParseForm(); err != nil {
		writeOAuthError(w, http.StatusBadRequest, "invalid_request", "Malformed form body")
		return
	}

	clientAuth, err := extractClientAuth(r)
	if err != nil {
		writeOAuthError(w, http.StatusBadRequest, "invalid_request", "Multiple client authentication methods")
		return
	}

	if err := h.svc.Revoke(r.Context(), oauthsvc.RevokeRequest{
		Auth:  clientAuth,
		Token: r.PostFormValue("token"),
	}); err != nil {
		if errors.Is(err, entity.ErrOAuthInvalidClient) {
			if clientAuth.UsedBasic {
				w.Header().Set("WWW-Authenticate", `Basic realm="subgen-oauth"`)
				writeOAuthError(w, http.StatusUnauthorized, "invalid_client", "Client authentication failed")

				return
			}

			writeOAuthError(w, http.StatusBadRequest, "invalid_client", "Client authentication failed")

			return
		}

		slog.Error("oauth revoke: failed", "client_id", clientAuth.ClientID, "ip", ip, "err", err)
		writeOAuthError(w, http.StatusInternalServerError, "server_error", "Revocation failed")

		return
	}

	slog.Info("oauth revoke: processed", "client_id", clientAuth.ClientID, "ip", ip)
	w.WriteHeader(http.StatusOK)
}

func (h *Handler) clearCSRFCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // G124: Secure follows publicBase scheme when clearing cookie
		Name:     csrfCookieName,
		Value:    "",
		Path:     "/oauth/authorize",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   strings.HasPrefix(h.svc.PublicBase(), "https://"),
		SameSite: http.SameSiteStrictMode,
	})
}

func extractClientAuth(r *http.Request) (oauthsvc.ClientAuth, error) {
	formID := r.PostFormValue("client_id")
	formSecret := r.PostFormValue("client_secret")

	if rawUser, rawPass, ok := r.BasicAuth(); ok {
		if formSecret != "" {
			return oauthsvc.ClientAuth{}, entity.ErrOAuthInvalidRequest
		}

		cid, err := url.QueryUnescape(rawUser)
		if err != nil {
			cid = rawUser
		}

		csec, err := url.QueryUnescape(rawPass)
		if err != nil {
			csec = rawPass
		}

		if formID != "" && formID != cid {
			return oauthsvc.ClientAuth{}, entity.ErrOAuthInvalidRequest
		}

		return oauthsvc.ClientAuth{
			ClientID:     cid,
			ClientSecret: csec,
			UsedBasic:    true,
		}, nil
	}

	return oauthsvc.ClientAuth{
		ClientID:     formID,
		ClientSecret: formSecret,
		UsedBasic:    false,
	}, nil
}

func csrfBindingFromValidated(v oauthsvc.ValidatedAuthorize) oauthsvc.CSRFBinding {
	return oauthsvc.CSRFBinding{
		ClientID:       v.Client.ClientID,
		RedirectURI:    v.RedirectURI,
		CodeChallenge:  v.CodeChallenge,
		Resource:       v.Resource,
		RequestedScope: v.RequestedScope,
		State:          v.State,
	}
}

func setAuthorizeSecurityHeaders(w http.ResponseWriter) {
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
}

func setOAuthEndpointHeaders(w http.ResponseWriter, methods, headers string) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", methods)
	w.Header().Set("Access-Control-Allow-Headers", headers)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
}

func redirectWithParams(w http.ResponseWriter, r *http.Request, base string, params map[string]string) {
	u, err := url.Parse(base)
	if err != nil {
		http.Error(w, "Invalid redirect URI.", http.StatusBadRequest)
		return
	}

	q := u.Query()

	for k, v := range params {
		if v != "" {
			q.Set(k, v)
		}
	}

	u.RawQuery = q.Encode()
	http.Redirect(w, r, u.String(), http.StatusFound)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeOAuthError(w http.ResponseWriter, status int, code, desc string) {
	writeJSON(w, status, struct {
		Error            string `json:"error"`
		ErrorDescription string `json:"error_description,omitempty"`
	}{
		Error:            code,
		ErrorDescription: desc,
	})
}

func parseFormScopes(raw []string) []entity.MCPScope {
	out := make([]entity.MCPScope, 0, len(raw))
	for _, s := range raw {
		sc := entity.MCPScope(strings.TrimSpace(s))
		if sc.Valid() {
			out = append(out, sc)
		}
	}

	return out
}

func scopeStrings(scopes []entity.MCPScope) []string {
	out := make([]string, 0, len(scopes))
	for _, sc := range scopes {
		out = append(out, sc.String())
	}

	return out
}

func scopeDescription(sc entity.MCPScope) string {
	switch sc {
	case entity.MCPScopeRead:
		return "Read service status, nodes, users, live stats, subscriptions, mihomo configs, and mirror status"
	case entity.MCPScopeWrite:
		return "Includes mcp:read plus create/edit/delete users, devices, mihomo configs, and refresh rule mirrors"
	case entity.MCPScopeAdmin:
		return "Includes mcp:write plus add/edit/delete nodes and import VLESS settings from 3x-ui panels"
	default:
		return ""
	}
}
