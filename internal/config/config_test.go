package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestLoad exercises Load straight from the environment. It must NOT run in parallel
// (neither the table nor the subtests): each case uses t.Setenv, and the Go test
// runtime panics if t.Setenv is called from a test that has called t.Parallel.
func TestLoad(t *testing.T) {
	validMCPToken := "0123456789abcdef0123456789abcdef"

	tt := []struct {
		name string

		env map[string]string

		want    Config
		wantErr bool // validate() returns plain fmt.Errorf, no sentinel to ErrorIs against
	}{
		{
			name: "error.missing_secret",
			env: map[string]string{
				"SUBGEN_SECRET":   "",
				"SUBGEN_TLS_CERT": "",
				"SUBGEN_TLS_KEY":  "",
			},
			wantErr: true,
		},
		{
			name: "error.tls_cert_without_key",
			env: map[string]string{
				"SUBGEN_SECRET":   "s3cr3t",
				"SUBGEN_TLS_CERT": "/etc/cert.pem",
				"SUBGEN_TLS_KEY":  "",
			},
			wantErr: true,
		},
		{
			name: "error.tls_key_without_cert",
			env: map[string]string{
				"SUBGEN_SECRET":         "s3cr3t",
				"SUBGEN_ADMIN_PASSWORD": "pw",
				"SUBGEN_TLS_CERT":       "",
				"SUBGEN_TLS_KEY":        "/etc/key.pem",
			},
			wantErr: true,
		},
		{
			name: "error.missing_admin_password",
			env: map[string]string{
				"SUBGEN_SECRET":         "s3cr3t",
				"SUBGEN_ADMIN_PASSWORD": "",
			},
			wantErr: true,
		},
		{
			name: "error.invalid_trusted_proxy",
			env: map[string]string{
				"SUBGEN_SECRET":          "s3cr3t",
				"SUBGEN_ADMIN_PASSWORD":  "pw",
				"SUBGEN_PUBLIC_BASE":     "https://subgen.example.com",
				"SUBGEN_TRUSTED_PROXIES": "not-an-ip",
			},
			wantErr: true,
		},
		{
			name: "error.missing_public_base",
			env: map[string]string{
				"SUBGEN_SECRET":         "s3cr3t",
				"SUBGEN_ADMIN_PASSWORD": "pw",
				"SUBGEN_PUBLIC_BASE":    "",
			},
			wantErr: true,
		},
		{
			name: "error.invalid_public_base",
			env: map[string]string{
				"SUBGEN_SECRET":         "s3cr3t",
				"SUBGEN_ADMIN_PASSWORD": "pw",
				"SUBGEN_PUBLIC_BASE":    "not-a-url",
			},
			wantErr: true,
		},
		{
			name: "error.mcp_without_public_base",
			env: map[string]string{
				"SUBGEN_SECRET":         "s3cr3t",
				"SUBGEN_ADMIN_PASSWORD": "pw",
				"SUBGEN_MCP_ENABLED":    "true",
			},
			wantErr: true,
		},
		{
			name: "error.mcp_invalid_max_scope",
			env: map[string]string{
				"SUBGEN_SECRET":         "s3cr3t",
				"SUBGEN_ADMIN_PASSWORD": "pw",
				"SUBGEN_PUBLIC_BASE":    "https://subgen.example.com",
				"SUBGEN_MCP_ENABLED":    "true",
				"SUBGEN_MCP_MAX_SCOPE":  "mcp:root",
			},
			wantErr: true,
		},
		{
			name: "error.mcp_short_static_token",
			env: map[string]string{
				"SUBGEN_SECRET":         "s3cr3t",
				"SUBGEN_ADMIN_PASSWORD": "pw",
				"SUBGEN_PUBLIC_BASE":    "https://subgen.example.com",
				"SUBGEN_MCP_ENABLED":    "true",
				"SUBGEN_MCP_TOKEN":      "too-short",
			},
			wantErr: true,
		},
		{
			name: "error.mcp_preregistered_missing_redirect_uris",
			env: map[string]string{
				"SUBGEN_SECRET":                  "s3cr3t",
				"SUBGEN_ADMIN_PASSWORD":          "pw",
				"SUBGEN_PUBLIC_BASE":             "https://subgen.example.com",
				"SUBGEN_MCP_ENABLED":             "true",
				"SUBGEN_MCP_OAUTH_CLIENT_ID":     "cid",
				"SUBGEN_MCP_OAUTH_CLIENT_SECRET": "csecret",
			},
			wantErr: true,
		},
		{
			name: "error.mcp_invalid_allowed_origin",
			env: map[string]string{
				"SUBGEN_SECRET":              "s3cr3t",
				"SUBGEN_ADMIN_PASSWORD":      "pw",
				"SUBGEN_PUBLIC_BASE":         "https://subgen.example.com",
				"SUBGEN_MCP_ENABLED":         "true",
				"SUBGEN_MCP_ALLOWED_ORIGINS": "https://example.com/path",
			},
			wantErr: true,
		},
		{
			name: "success.defaults",
			env: map[string]string{
				"SUBGEN_SECRET":         "s3cr3t",
				"SUBGEN_ADMIN_PASSWORD": "pw",
				"SUBGEN_PUBLIC_BASE":    "https://sub.example:2097",
				"SUBGEN_TLS_CERT":       "",
				"SUBGEN_TLS_KEY":        "",
			},
			want: Config{
				Database:      Database{DBPath: "db/subgen.db"},
				StaticDir:     "",
				Listen:        "0.0.0.0:2097",
				PublicBase:    "https://sub.example:2097",
				Secret:        "s3cr3t",
				AdminUser:     "admin",
				AdminPassword: "pw",
				MCPMaxScope:   "mcp:admin",
				MCPDCREnabled: true,
			},
		},
		{
			name: "success.static_dir_and_overrides",
			env: map[string]string{
				"SUBGEN_SECRET":         "s3cr3t",
				"SUBGEN_ADMIN_PASSWORD": "pw",
				"SUBGEN_PUBLIC_BASE":    "https://sub.example:2097/",
				"SUBGEN_STATIC_DIR":     "/srv/static",
				"SUBGEN_TLS_CERT":       "/etc/cert.pem",
				"SUBGEN_TLS_KEY":        "/etc/key.pem",
				"SUBGEN_LISTEN":         "127.0.0.1:9999",
			},
			want: Config{
				Database:      Database{DBPath: "db/subgen.db"},
				StaticDir:     "/srv/static",
				Listen:        "127.0.0.1:9999",
				PublicBase:    "https://sub.example:2097/",
				TLSCert:       "/etc/cert.pem",
				TLSKey:        "/etc/key.pem",
				Secret:        "s3cr3t",
				AdminUser:     "admin",
				AdminPassword: "pw",
				MCPMaxScope:   "mcp:admin",
				MCPDCREnabled: true,
			},
		},
		{
			name: "success.mcp_enabled_full",
			env: map[string]string{
				"SUBGEN_SECRET":                  "s3cr3t",
				"SUBGEN_ADMIN_PASSWORD":          "pw",
				"SUBGEN_PUBLIC_BASE":             "https://subgen.example.com",
				"SUBGEN_TRUSTED_PROXIES":         "127.0.0.1/32, ::1",
				"SUBGEN_MCP_ENABLED":             "true",
				"SUBGEN_MCP_TOKEN":               validMCPToken,
				"SUBGEN_MCP_OAUTH_SECRET":        "oauth-secret",
				"SUBGEN_MCP_MAX_SCOPE":           "mcp:write",
				"SUBGEN_MCP_DCR_ENABLED":         "false",
				"SUBGEN_MCP_ALLOWED_ORIGINS":     "https://gemini.google.com, https://claude.ai",
				"SUBGEN_MCP_OAUTH_CLIENT_ID":     "cid",
				"SUBGEN_MCP_OAUTH_CLIENT_SECRET": "csecret",
				"SUBGEN_MCP_OAUTH_REDIRECT_URIS": "https://antigravity.google/oauth-callback",
			},
			want: Config{
				Database:             Database{DBPath: "db/subgen.db"},
				Listen:               "0.0.0.0:2097",
				PublicBase:           "https://subgen.example.com",
				Secret:               "s3cr3t",
				AdminUser:            "admin",
				AdminPassword:        "pw",
				TrustedProxies:       []string{"127.0.0.1/32", "::1"},
				MCPEnabled:           true,
				MCPToken:             validMCPToken,
				MCPOAuthSecret:       "oauth-secret",
				MCPMaxScope:          "mcp:write",
				MCPDCREnabled:        false,
				MCPAllowedOrigins:    []string{"https://gemini.google.com", "https://claude.ai"},
				MCPOAuthClientID:     "cid",
				MCPOAuthClientSecret: "csecret",
				MCPOAuthRedirectURIs: []string{"https://antigravity.google/oauth-callback"},
			},
		},
	}

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			for _, k := range allKeys {
				t.Setenv(k, "")
			}

			for k, v := range tc.env {
				t.Setenv(k, v)
			}

			got, err := Load("")

			if tc.wantErr {
				require.Error(t, err)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

// allKeys is every SUBGEN_* variable Load consults; the test clears them all per case.
var allKeys = []string{
	"SUBGEN_DB_PATH",
	"SUBGEN_STATIC_DIR",
	"SUBGEN_LISTEN",
	"SUBGEN_TLS_CERT",
	"SUBGEN_TLS_KEY",
	"SUBGEN_PUBLIC_BASE",
	"SUBGEN_SECRET",
	"SUBGEN_ADMIN_USER",
	"SUBGEN_ADMIN_PASSWORD",
	"SUBGEN_TRUSTED_PROXIES",
	"SUBGEN_MCP_ENABLED",
	"SUBGEN_MCP_TOKEN",
	"SUBGEN_MCP_OAUTH_SECRET",
	"SUBGEN_MCP_MAX_SCOPE",
	"SUBGEN_MCP_DCR_ENABLED",
	"SUBGEN_MCP_ALLOWED_ORIGINS",
	"SUBGEN_MCP_OAUTH_CLIENT_ID",
	"SUBGEN_MCP_OAUTH_CLIENT_SECRET",
	"SUBGEN_MCP_OAUTH_REDIRECT_URIS",
}
