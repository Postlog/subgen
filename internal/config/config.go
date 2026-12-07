// Package config holds subgen's bootstrap configuration, read entirely from the
// environment (optionally seeded from a local .env file) via struct tags. It
// carries NO operational data — nodes, rules, rule-providers, the connection
// selector and the base YAML live in the SQLite store and are read by the service
// layer. Config does not flow through the layers: main reads it and passes the
// concrete primitive fields each component needs.
package config

import "path/filepath"

// Database is the bootstrap configuration shared by the API and refresh command.
type Database struct {
	DBPath string `env:"SUBGEN_DB_PATH" envDefault:"db/subgen.db"`
}

// MirrorDir is the shared directory for published rule files.
func (db Database) MirrorDir() string {
	return filepath.Join(filepath.Dir(db.DBPath), "rulesets")
}

// Config is subgen's resolved bootstrap configuration.
type Config struct {
	Database
	StaticDir            string   `env:"SUBGEN_STATIC_DIR"`
	Listen               string   `env:"SUBGEN_LISTEN" envDefault:"0.0.0.0:2097"`
	TLSCert              string   `env:"SUBGEN_TLS_CERT"`
	TLSKey               string   `env:"SUBGEN_TLS_KEY"`
	PublicBase           string   `env:"SUBGEN_PUBLIC_BASE"`
	Secret               string   `env:"SUBGEN_SECRET"`
	AdminUser            string   `env:"SUBGEN_ADMIN_USER" envDefault:"admin"`
	AdminPassword        string   `env:"SUBGEN_ADMIN_PASSWORD"`
	TrustedProxies       []string `env:"SUBGEN_TRUSTED_PROXIES" envSeparator:","`
	MCPEnabled           bool     `env:"SUBGEN_MCP_ENABLED"`
	MCPToken             string   `env:"SUBGEN_MCP_TOKEN"`
	MCPOAuthSecret       string   `env:"SUBGEN_MCP_OAUTH_SECRET"`
	MCPMaxScope          string   `env:"SUBGEN_MCP_MAX_SCOPE" envDefault:"mcp:admin"`
	MCPDCREnabled        bool     `env:"SUBGEN_MCP_DCR_ENABLED" envDefault:"true"`
	MCPAllowedOrigins    []string `env:"SUBGEN_MCP_ALLOWED_ORIGINS" envSeparator:","`
	MCPOAuthClientID     string   `env:"SUBGEN_MCP_OAUTH_CLIENT_ID"`
	MCPOAuthClientSecret string   `env:"SUBGEN_MCP_OAUTH_CLIENT_SECRET"`
	MCPOAuthRedirectURIs []string `env:"SUBGEN_MCP_OAUTH_REDIRECT_URIS" envSeparator:","`
	AllowPrivateRulesets bool     `env:"SUBGEN_ALLOW_PRIVATE_RULESETS"`
}

// TLSEnabled reports whether HTTPS should be served (both cert and key set).
func (c Config) TLSEnabled() bool { return c.TLSCert != "" && c.TLSKey != "" }
