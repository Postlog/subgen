// Package server assembles subgen's MCP server, Streamable HTTP transport (Stateless),
// Bearer authentication, Origin/Host protection, concurrency/timeout limits, scope
// enforcement, and structured audit logging.
package server

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/postlog/subgen/internal/entity"
)

const (
	defaultMaxConcurrent  = 8
	defaultRequestTimeout = 30 * time.Second
	maxMCPRequestBytes    = 1 << 20 // 1 MiB
)

const serverInstructions = `subgen is a Mihomo (Clash.Meta) subscription server backed by SQLite and 3x-ui panels.

Key conventions and workflows:
- All tools use the subgen_ prefix to avoid name collisions with 3x-ui MCP servers.
- Mihomo configs: omit user_id to target the shared base config (scope="base"); pass user_id to target a per-user custom config (scope="custom").
- Recommended Mihomo edit workflow: subgen_get_mihomo_schema -> subgen_get_mihomo_config -> subgen_validate_mihomo_config -> subgen_patch_mihomo_config (pass expected_revision from subgen_get_mihomo_config for optimistic locking).
- Array replacement: in subgen_patch_mihomo_config, providing groups, rules, providers, or inbound_aliases replaces that entire array (no element-level merge). Always fetch the current config first and preserve existing entries such as the trailing MATCH rule.
- Index references: group_idx and provider_idx are 0-based indices into the groups and providers arrays. Recompute them if you insert, delete, or reorder groups or providers.
- Nodes and inbounds: kind="vless" inbounds are managed on 3x-ui panels; kind="hysteria2" inbounds are stored in subgen only and never provisioned on 3x-ui. Changing panel_base_url or panel_base_path on an existing node requires passing a new token.
- Fleet overview: prefer subgen_get_fleet_snapshot for a single-call view of nodes, users, and cached live observations; use subgen_get_users_live(refresh=true) only when fresh 3x-ui counters are required (5s server-side cooldown).
- Safe reads: subgen_render_user_subscription, subgen_render_user_proxy_provider, and subgen_render_user_rule_provider preview subscription YAML and live provider payloads without recording a client fetch; subgen_list_users omits subscription links unless include_links=true.
- Outbound proxies: use subgen_list_proxies / subgen_save_proxy / subgen_delete_proxy / subgen_test_proxy to manage HTTP/HTTPS/SOCKS5 proxies for 3x-ui panels and mirrored external rule-providers. Credentials are split into username (returned as-is) and password (hidden by default; pass show_password=true with mcp:admin scope to reveal; omit url/username/password on update to preserve stored values). You can also bind proxy_ids directly via subgen_save_node and subgen_patch_mihomo_config.`

// NewServer builds the core MCP server instance to which tool packages register handlers.
func NewServer(version string) *mcp.Server {
	if version == "" {
		version = "dev"
	}

	return mcp.NewServer(
		&mcp.Implementation{
			Name:    "subgen",
			Version: version,
		},
		&mcp.ServerOptions{
			Instructions: serverInstructions,
		},
	)
}

// AddScopedTool registers a typed MCP tool wrapped with hierarchical scope enforcement,
// structured audit logging, and safe error sanitization.
func AddScopedTool[In, Out any](
	s *mcp.Server,
	tool *mcp.Tool,
	required entity.MCPScope,
	h mcp.ToolHandlerFor[In, Out],
) {
	if tool.InputSchema == nil {
		tool.InputSchema = InputSchemaFor[In]()
	}

	mcp.AddTool(s, tool, func(ctx context.Context, req *mcp.CallToolRequest, input In) (*mcp.CallToolResult, Out, error) {
		var zero Out

		ti := auth.TokenInfoFromContext(ctx)
		authMethod, clientID, familyID := tokenAuditFields(ti)

		if !hasRequiredScope(ti, required) {
			slog.Warn("mcp tool: forbidden",
				"tool", tool.Name,
				"required_scope", required.String(),
				"auth_method", authMethod,
				"client_id", clientID,
				"family_id", familyID,
			)

			return nil, zero, ForbiddenError("insufficient scope: requires " + required.String())
		}

		start := time.Now()
		res, out, err := h(ctx, req, input)
		durationMS := time.Since(start).Milliseconds()

		if err != nil {
			if te, ok := asToolError(err); ok {
				slog.Warn("mcp tool: error",
					"tool", tool.Name,
					"auth_method", authMethod,
					"client_id", clientID,
					"family_id", familyID,
					"duration_ms", durationMS,
					"error_code", te.Code,
				)

				return nil, zero, te
			}

			slog.Error("mcp tool: internal failure",
				"tool", tool.Name,
				"auth_method", authMethod,
				"client_id", clientID,
				"family_id", familyID,
				"duration_ms", durationMS,
				"err", err,
			)

			return nil, zero, InternalError("internal server error")
		}

		slog.Info("mcp tool: ok",
			"tool", tool.Name,
			"auth_method", authMethod,
			"client_id", clientID,
			"family_id", familyID,
			"duration_ms", durationMS,
		)

		return res, out, nil
	})
}

type grantedScopesCtxKey struct{}

// HasScope reports whether the MCP request context satisfies required scope.
func HasScope(ctx context.Context, required entity.MCPScope) bool {
	if scopes, ok := ctx.Value(grantedScopesCtxKey{}).([]string); ok {
		return hasRequiredScope(&auth.TokenInfo{Scopes: scopes}, required)
	}

	return hasRequiredScope(auth.TokenInfoFromContext(ctx), required)
}

// WithScopes attaches granted MCP scopes to ctx (for unit tests invoking tool handlers directly).
func WithScopes(ctx context.Context, scopes ...entity.MCPScope) context.Context {
	raw := make([]string, len(scopes))
	for i, s := range scopes {
		raw[i] = s.String()
	}

	return context.WithValue(ctx, grantedScopesCtxKey{}, raw)
}

func hasRequiredScope(ti *auth.TokenInfo, required entity.MCPScope) bool {
	if ti == nil {
		return false
	}

	for _, raw := range ti.Scopes {
		if entity.MCPScope(raw).Satisfies(required) {
			return true
		}
	}

	return false
}

func tokenAuditFields(ti *auth.TokenInfo) (authMethod, clientID, familyID string) {
	if ti == nil || ti.Extra == nil {
		return "none", "", ""
	}

	if v, ok := ti.Extra["auth_method"].(string); ok {
		authMethod = v
	}

	if v, ok := ti.Extra["client_id"].(string); ok {
		clientID = v
	}

	if v, ok := ti.Extra["family_id"].(string); ok {
		familyID = v
	}

	return authMethod, clientID, familyID
}

// HTTPParams configures the Streamable HTTP transport wrapper for /mcp.
type HTTPParams struct {
	PublicBase     string
	AllowedOrigins []string
	Verifier       auth.TokenVerifier
	MaxConcurrent  int
	RequestTimeout time.Duration
}

// NewHTTPHandler returns the complete HTTP handler for /mcp:
// Origin/Host validation -> Bearer token verification -> concurrency/timeout guard ->
// stateless Streamable HTTP MCP handler.
func NewHTTPHandler(srv *mcp.Server, p HTTPParams) http.Handler {
	maxConc := p.MaxConcurrent
	if maxConc <= 0 {
		maxConc = defaultMaxConcurrent
	}

	reqTimeout := p.RequestTimeout
	if reqTimeout <= 0 {
		reqTimeout = defaultRequestTimeout
	}

	stream := mcp.NewStreamableHTTPHandler(
		func(*http.Request) *mcp.Server { return srv },
		&mcp.StreamableHTTPOptions{
			Stateless:                    true,
			MaxRequestBodyBytes:          maxMCPRequestBytes,
			PropagateRequestCancellation: true,
		},
	)

	guarded := concurrencyAndTimeout(stream, maxConc, reqTimeout)

	base := strings.TrimRight(strings.TrimSpace(p.PublicBase), "/")
	authMiddleware := auth.RequireBearerToken(p.Verifier, &auth.RequireBearerTokenOptions{
		ResourceMetadataURL: base + "/.well-known/oauth-protected-resource/mcp",
	})

	return originAndHostGuard(authMiddleware(guarded), base, p.AllowedOrigins)
}

func concurrencyAndTimeout(next http.Handler, maxConc int, timeout time.Duration) http.Handler {
	sem := make(chan struct{}, maxConc)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case sem <- struct{}{}:
			defer func() { <-sem }()
		case <-r.Context().Done():
			http.Error(w, "request canceled", http.StatusServiceUnavailable)
			return
		default:
			http.Error(w, "too many concurrent MCP requests", http.StatusTooManyRequests)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func originAndHostGuard(next http.Handler, publicBase string, extraOrigins []string) http.Handler {
	allowedOrigins := make(map[string]bool)
	allowedHosts := make(map[string]bool)
	allowLoopbackHost := false

	addOrigin := func(raw string) {
		origin, host := parseOriginAndHost(raw)
		if origin != "" {
			allowedOrigins[origin] = true
		}

		if host != "" {
			allowedHosts[host] = true
			if isLoopbackHost(host) {
				allowLoopbackHost = true
			}
		}
	}

	addOrigin(publicBase)

	for _, o := range extraOrigins {
		addOrigin(o)
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(allowedHosts) > 0 && r.Host != "" && !hostAllowed(r.Host, allowedHosts, allowLoopbackHost) {
			slog.Warn("mcp http: rejected host header", "host", r.Host)
			http.Error(w, "forbidden host", http.StatusForbidden)

			return
		}

		origin := strings.TrimSpace(r.Header.Get("Origin"))
		if origin != "" {
			normOrigin, _ := parseOriginAndHost(origin)
			if normOrigin == "" || !allowedOrigins[normOrigin] {
				slog.Warn("mcp http: rejected origin", "origin", origin)
				http.Error(w, "forbidden origin", http.StatusForbidden)

				return
			}

			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Expose-Headers", "WWW-Authenticate, Mcp-Session-Id")
		}

		if r.Method == http.MethodOptions {
			w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Accept, Mcp-Session-Id, Mcp-Protocol-Version")
			w.WriteHeader(http.StatusNoContent)

			return
		}

		next.ServeHTTP(w, r)
	})
}

func parseOriginAndHost(raw string) (origin, host string) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", ""
	}

	scheme := strings.ToLower(u.Scheme)
	h := strings.ToLower(u.Host)

	if scheme == "https" && strings.HasSuffix(h, ":443") {
		h = strings.TrimSuffix(h, ":443")
	}

	if scheme == "http" && strings.HasSuffix(h, ":80") {
		h = strings.TrimSuffix(h, ":80")
	}

	return scheme + "://" + h, h
}

func hostAllowed(reqHost string, allowed map[string]bool, allowLoopback bool) bool {
	h := strings.ToLower(strings.TrimSpace(reqHost))
	if allowed[h] {
		return true
	}

	stripped := stripHostPort(h)
	if allowed[stripped] {
		return true
	}

	return allowLoopback && isLoopbackHost(stripped)
}

func isLoopbackHost(host string) bool {
	h := stripHostPort(strings.ToLower(host))
	return h == "localhost" || h == "127.0.0.1" || h == "::1"
}

func stripHostPort(host string) string {
	h, _, err := net.SplitHostPort(host)
	if err != nil {
		return strings.Trim(host, "[]")
	}

	return h
}
