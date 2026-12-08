package entity

import (
	"errors"
	"strings"
)

// MCPScope is a hierarchical OAuth 2.1 scope governing MCP tool access.
// Higher levels imply lower ones: admin > write > read.
type MCPScope string

const (
	MCPScopeRead  MCPScope = "mcp:read"
	MCPScopeWrite MCPScope = "mcp:write"
	MCPScopeAdmin MCPScope = "mcp:admin"
)

// Valid reports whether s is a recognised MCP scope.
func (s MCPScope) Valid() bool {
	switch s {
	case MCPScopeRead, MCPScopeWrite, MCPScopeAdmin:
		return true
	default:
		return false
	}
}

// Rank returns the hierarchical level of s (0 for unknown).
func (s MCPScope) Rank() int {
	switch s {
	case MCPScopeRead:
		return 1
	case MCPScopeWrite:
		return 2
	case MCPScopeAdmin:
		return 3
	default:
		return 0
	}
}

// Satisfies reports whether s grants at least the requested scope.
func (s MCPScope) Satisfies(required MCPScope) bool {
	return s.Rank() > 0 && required.Rank() > 0 && s.Rank() >= required.Rank()
}

// String returns the wire scope string.
func (s MCPScope) String() string { return string(s) }

// ExpandMCPScopes returns the ordered list of scopes implied by maxScope (inclusive).
func ExpandMCPScopes(maxScope MCPScope) []string {
	switch maxScope {
	case MCPScopeRead:
		return []string{string(MCPScopeRead)}
	case MCPScopeWrite:
		return []string{string(MCPScopeRead), string(MCPScopeWrite)}
	case MCPScopeAdmin:
		return []string{string(MCPScopeRead), string(MCPScopeWrite), string(MCPScopeAdmin)}
	default:
		return nil
	}
}

// ParseMCPScopes parses a space-delimited OAuth scope string into validated unique scopes
// ordered by rank. Empty input returns nil with no error.
func ParseMCPScopes(raw string) ([]MCPScope, error) {
	fields := strings.Fields(raw)
	if len(fields) == 0 {
		return nil, nil
	}

	seen := map[MCPScope]bool{}

	for _, f := range fields {
		sc := MCPScope(f)
		if !sc.Valid() {
			return nil, ErrOAuthInvalidScope
		}

		seen[sc] = true
	}

	out := make([]MCPScope, 0, len(seen))
	for _, sc := range []MCPScope{MCPScopeRead, MCPScopeWrite, MCPScopeAdmin} {
		if seen[sc] {
			out = append(out, sc)
		}
	}

	return out, nil
}

// OAuthClient is a registered MCP OAuth 2.1 client (either DCR-created or pre-registered).
type OAuthClient struct {
	ClientID                string
	ClientSecretHash        string // SHA-256 hex, empty for public clients
	ClientName              string
	RedirectURIs            []string
	TokenEndpointAuthMethod string // "none" | "client_secret_post" | "client_secret_basic"
	CreatedAt               int64
	LastUsedAt              int64
	PreRegistered           bool
}

// OAuthCode is a single-use authorization code bound to PKCE S256 and RFC 8707 resource.
type OAuthCode struct {
	CodeHash      string
	ClientID      string
	RedirectURI   string
	CodeChallenge string
	Resource      string
	Scope         string
	FamilyID      string
	ExpiresAt     int64
	UsedAt        int64
}

// OAuthRefreshToken is one persisted refresh token belonging to a rotation family.
type OAuthRefreshToken struct {
	TokenHash       string
	FamilyID        string
	ClientID        string
	CredEpoch       string
	Resource        string
	Scope           string
	ExpiresAt       int64
	FamilyExpiresAt int64
	RevokedAt       int64
	ReplacedBy      string
	CreatedAt       int64
}

// OAuthTokenPair is returned by /oauth/token on code exchange or refresh.
type OAuthTokenPair struct {
	AccessToken  string
	RefreshToken string
	TokenType    string
	ExpiresIn    int64
	Scope        string
}

// OAuthSession summarizes one active refresh-token family for operator inspection and revocation.
type OAuthSession struct {
	FamilyID        string
	ClientID        string
	ClientName      string
	Scope           string
	CreatedAt       int64
	ExpiresAt       int64
	FamilyExpiresAt int64
}

// ServiceStatus holds read-only SQLite summary counters for the get_status MCP tool.
type ServiceStatus struct {
	NodesCount            int
	InboundsCount         int
	UsersCount            int
	CustomConfigsCount    int
	MirroredProviders     int
	MirrorCatalogRevision int64
	BaseMihomoRevision    int64
	LastMigration         string
}

// OAuth 2.1 domain sentinel errors.
var (
	ErrOAuthInvalidRequest    = errors.New("invalid oauth request")
	ErrOAuthInvalidClient     = errors.New("invalid oauth client")
	ErrOAuthInvalidGrant      = errors.New("invalid oauth grant")
	ErrOAuthInvalidRedirect   = errors.New("invalid oauth redirect uri")
	ErrOAuthInvalidScope      = errors.New("invalid oauth scope")
	ErrOAuthInvalidResource   = errors.New("invalid oauth resource")
	ErrOAuthInvalidCSRF       = errors.New("invalid oauth csrf token")
	ErrOAuthUnauthorized      = errors.New("invalid admin credentials")
	ErrOAuthDCRDisabled       = errors.New("dynamic client registration disabled")
	ErrOAuthTokenReuse        = errors.New("refresh token reuse detected")
	ErrOAuthCodeReplay        = errors.New("authorization code replay detected")
	ErrOAuthSessionNotFound   = errors.New("oauth session not found")
	ErrOAuthRateLimited       = errors.New("oauth rate limited")
	ErrOAuthUnsupportedGrant  = errors.New("unsupported oauth grant type")
	ErrOAuthUnsupportedMethod = errors.New("unsupported code challenge method")
)
