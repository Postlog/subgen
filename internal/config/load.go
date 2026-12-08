package config

import (
	"bufio"
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"strings"

	"github.com/caarlos0/env/v11"

	"github.com/postlog/subgen/internal/entity"
)

const minMCPTokenLen = 32

// Load builds the bootstrap config from the process environment. If envFile is
// non-empty and the file exists, its KEY=VALUE lines are loaded first (without
// overriding variables already set in the environment), so a local `.env` next to
// the binary and a systemd/Docker EnvironmentFile both work. The struct is then
// parsed from the environment via its `env` tags and validated.
func Load(envFile string) (Config, error) {
	if err := loadDotenv(envFile); err != nil {
		return Config{}, err
	}

	var c Config
	if err := env.Parse(&c); err != nil {
		return Config{}, fmt.Errorf("parse env: %w", err)
	}

	c.TrustedProxies = cleanList(c.TrustedProxies)
	c.MCPAllowedOrigins = cleanList(c.MCPAllowedOrigins)
	c.MCPOAuthRedirectURIs = cleanList(c.MCPOAuthRedirectURIs)

	if err := validate(c); err != nil {
		return Config{}, err
	}

	return c, nil
}

// LoadDatabase loads the database path for standalone commands.
func LoadDatabase(envFile string) (Database, error) {
	if err := loadDotenv(envFile); err != nil {
		return Database{}, err
	}

	return env.ParseAs[Database]()
}

func validate(c Config) error {
	if c.Listen == "" {
		return fmt.Errorf("SUBGEN_LISTEN is required")
	}

	if c.Secret == "" {
		return fmt.Errorf("SUBGEN_SECRET is required (openssl rand -hex 32)")
	}

	if c.AdminPassword == "" {
		return fmt.Errorf("SUBGEN_ADMIN_PASSWORD is required (gates the admin API)")
	}

	if c.PublicBase == "" {
		return fmt.Errorf("SUBGEN_PUBLIC_BASE is required (e.g. https://sub.example.com)")
	}

	if !validPublicBase(c.PublicBase) {
		return fmt.Errorf("SUBGEN_PUBLIC_BASE must be an http:// or https:// URL with a host")
	}

	if (c.TLSCert == "") != (c.TLSKey == "") {
		return fmt.Errorf("set both SUBGEN_TLS_CERT and SUBGEN_TLS_KEY, or neither (plain HTTP)")
	}

	for _, cidr := range c.TrustedProxies {
		if _, err := netip.ParsePrefix(cidr); err != nil {
			if _, addrErr := netip.ParseAddr(cidr); addrErr != nil {
				return fmt.Errorf("invalid SUBGEN_TRUSTED_PROXIES entry %q", cidr)
			}
		}
	}

	return validateMCP(c)
}

func validateMCP(c Config) error {
	if !c.MCPEnabled {
		return nil
	}

	if !validPublicBase(c.PublicBase) {
		return fmt.Errorf("SUBGEN_PUBLIC_BASE must be a valid http(s)://host[:port] URL when SUBGEN_MCP_ENABLED=true")
	}

	if !entity.MCPScope(c.MCPMaxScope).Valid() {
		return fmt.Errorf("SUBGEN_MCP_MAX_SCOPE must be one of mcp:read, mcp:write, mcp:admin")
	}

	if c.MCPToken != "" && len(c.MCPToken) < minMCPTokenLen {
		return fmt.Errorf("SUBGEN_MCP_TOKEN must be at least %d characters when set", minMCPTokenLen)
	}

	hasID := c.MCPOAuthClientID != ""
	hasSecret := c.MCPOAuthClientSecret != ""
	hasURIs := len(c.MCPOAuthRedirectURIs) > 0

	if hasID || hasSecret || hasURIs {
		if !hasID || !hasSecret || !hasURIs {
			return fmt.Errorf("SUBGEN_MCP_OAUTH_CLIENT_ID, SUBGEN_MCP_OAUTH_CLIENT_SECRET, and SUBGEN_MCP_OAUTH_REDIRECT_URIS must all be set together")
		}
	}

	for _, origin := range c.MCPAllowedOrigins {
		if !validOrigin(origin) {
			return fmt.Errorf("invalid SUBGEN_MCP_ALLOWED_ORIGINS entry %q", origin)
		}
	}

	return nil
}

func validPublicBase(raw string) bool {
	u, err := url.Parse(strings.TrimRight(strings.TrimSpace(raw), "/"))
	if err != nil {
		return false
	}

	return (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && u.User == nil && u.RawQuery == "" && u.Fragment == ""
}

func validOrigin(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}

	return (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && u.Path == "" && u.RawQuery == "" && u.Fragment == "" && u.User == nil
}

func cleanList(in []string) []string {
	var out []string

	for _, v := range in {
		v = strings.TrimSpace(v)
		if v != "" {
			out = append(out, v)
		}
	}

	return out
}

// loadDotenv parses a minimal .env file (KEY=VALUE per line, # comments, optional
// surrounding quotes) and sets any variable not already present in the environment.
func loadDotenv(path string) error {
	if path == "" {
		return nil
	}

	f, err := os.Open(path) //nolint:gosec // path is the operator-supplied -env flag
	if err != nil {
		if os.IsNotExist(err) {
			return nil // a missing .env is fine; rely on the real environment
		}

		return fmt.Errorf("read %s: %w", path, err)
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		line = strings.TrimPrefix(line, "export ")

		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}

		key = strings.TrimSpace(key)

		val = strings.TrimSpace(val)
		if len(val) >= 2 && (val[0] == '"' || val[0] == '\'') && val[len(val)-1] == val[0] {
			val = val[1 : len(val)-1]
		}

		if _, set := os.LookupEnv(key); !set {
			_ = os.Setenv(key, val)
		}
	}

	return sc.Err()
}
