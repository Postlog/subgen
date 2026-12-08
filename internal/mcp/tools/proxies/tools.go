// Package proxies registers the 4 outbound proxy management MCP tools
// (list_proxies, save_proxy, delete_proxy, test_proxy).
package proxies

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/postlog/subgen/internal/entity"
	mcpserver "github.com/postlog/subgen/internal/mcp/server"
	"github.com/postlog/subgen/internal/netproxy"
	"github.com/postlog/subgen/internal/utils"
)

// Tools groups all outbound proxy MCP handlers.
type Tools struct {
	svc   proxiesService
	nodes nodesRepo
}

// New constructs the outbound proxies MCP toolset.
func New(svc proxiesService, nodes nodesRepo) *Tools {
	return &Tools{svc: svc, nodes: nodes}
}

// Register adds all 4 outbound proxy tools to the MCP server.
func (t *Tools) Register(s *mcp.Server) {
	mcpserver.AddScopedTool(
		s,
		&mcp.Tool{
			Name:        "subgen_list_proxies",
			Description: "List configured outbound proxies along with selectable 3x-ui nodes and mirrored external rule-providers. Returns bare url, redacted_url (with bullet-masked password), username as-is, and has_password. Pass show_password=true (requires mcp:admin scope) to include plaintext passwords.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "List outbound proxies",
				ReadOnlyHint:    true,
				DestructiveHint: utils.Ptr(false),
				IdempotentHint:  true,
				OpenWorldHint:   utils.Ptr(false),
			},
		},
		entity.MCPScopeRead,
		t.ListProxies,
	)

	mcpserver.AddScopedTool(
		s,
		&mcp.Tool{
			Name:        "subgen_save_proxy",
			Description: "Create (id omitted or 0) or update an outbound proxy (http, https, socks5, socks5h) with optional separate username/password and bindings to 3x-ui nodes and mirrored external rule-providers. On update, omit url, username, or password to preserve stored values (pass empty string to clear username/password); omit node_ids or rule_providers to preserve existing bindings, or pass an array to replace them completely.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Save outbound proxy",
				IdempotentHint:  true,
				DestructiveHint: utils.Ptr(true),
				OpenWorldHint:   utils.Ptr(false),
			},
		},
		entity.MCPScopeAdmin,
		t.SaveProxy,
	)

	mcpserver.AddScopedTool(
		s,
		&mcp.Tool{
			Name:        "subgen_delete_proxy",
			Description: "Delete an outbound proxy by id and remove all of its node and rule-provider bindings.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Delete outbound proxy",
				IdempotentHint:  true,
				DestructiveHint: utils.Ptr(true),
				OpenWorldHint:   utils.Ptr(false),
			},
		},
		entity.MCPScopeAdmin,
		t.DeleteProxy,
	)

	mcpserver.AddScopedTool(
		s,
		&mcp.Tool{
			Name:        "subgen_test_proxy",
			Description: "Probe an outbound proxy for TCP reachability and protocol handshake (SOCKS5 method negotiation/auth or HTTP/TLS connect) without persisting anything. Pass either id (saved proxy) or url (with optional username and password).",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Test outbound proxy",
				ReadOnlyHint:    true,
				DestructiveHint: utils.Ptr(false),
				IdempotentHint:  true,
				OpenWorldHint:   utils.Ptr(true),
			},
		},
		entity.MCPScopeAdmin,
		t.TestProxy,
	)
}

// ---- shared DTOs ------------------------------------------------------------

// RuleProviderTargetDTO identifies one mirrored external rule-provider inside a Mihomo config.
type RuleProviderTargetDTO struct {
	ConfigID int64  `json:"config_id" jsonschema:"Mihomo config ID (base or user custom config) from subgen_list_proxies mirrored_providers."`
	Name     string `json:"name" jsonschema:"Exact rule-provider name within that config."`
}

// ProxyOut represents one outbound proxy; password is only populated when show_password=true.
type ProxyOut struct {
	ID            int64                   `json:"id"`
	Name          string                  `json:"name"`
	URL           string                  `json:"url"`
	RedactedURL   string                  `json:"redacted_url"`
	Username      string                  `json:"username,omitempty"`
	HasPassword   bool                    `json:"has_password"`
	Password      string                  `json:"password,omitempty"`
	Enabled       bool                    `json:"enabled"`
	NodeIDs       []int64                 `json:"node_ids"`
	RuleProviders []RuleProviderTargetDTO `json:"rule_providers"`
}

// ProxyNodeOption describes a selectable 3x-ui node target.
type ProxyNodeOption struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	PanelBaseURL string `json:"panel_base_url"`
}

// MirroredProviderOptionOut describes a selectable mirrored external rule-provider target.
type MirroredProviderOptionOut struct {
	ConfigID    int64  `json:"config_id"`
	UserID      *int64 `json:"user_id,omitempty"`
	UserName    string `json:"user_name,omitempty"`
	ConfigLabel string `json:"config_label"`
	Name        string `json:"name"`
	URL         string `json:"url"`
}

func proxyToOut(p entity.OutboundProxy, showPassword bool) ProxyOut {
	nodeIDs := make([]int64, len(p.NodeIDs))
	copy(nodeIDs, p.NodeIDs)

	rps := make([]RuleProviderTargetDTO, 0, len(p.RuleProviders))
	for _, rp := range p.RuleProviders {
		rps = append(rps, RuleProviderTargetDTO{
			ConfigID: rp.ConfigID,
			Name:     rp.Name,
		})
	}

	baseURL, username, password := netproxy.SplitURL(p.URL)

	out := ProxyOut{
		ID:            p.ID,
		Name:          p.Name,
		URL:           baseURL,
		RedactedURL:   netproxy.RedactURL(p.URL),
		Username:      username,
		HasPassword:   password != "",
		Enabled:       p.Enabled,
		NodeIDs:       nodeIDs,
		RuleProviders: rps,
	}
	if showPassword && password != "" {
		out.Password = password
	}

	return out
}

// ---- list_proxies -----------------------------------------------------------

type ListProxiesInput struct {
	ShowPassword bool `json:"show_password,omitempty" jsonschema:"When true, include the plaintext proxy password in each entry (requires mcp:admin scope; defaults to false)."`
}

type ListProxiesOutput struct {
	Proxies           []ProxyOut                  `json:"proxies"`
	Nodes             []ProxyNodeOption           `json:"nodes"`
	MirroredProviders []MirroredProviderOptionOut `json:"mirrored_providers"`
}

func (t *Tools) ListProxies(ctx context.Context, _ *mcp.CallToolRequest, in ListProxiesInput) (*mcp.CallToolResult, ListProxiesOutput, error) {
	if in.ShowPassword && !mcpserver.HasScope(ctx, entity.MCPScopeAdmin) {
		return nil, ListProxiesOutput{}, mcpserver.ForbiddenError("show_password=true requires mcp:admin scope")
	}

	list, err := t.svc.List(ctx)
	if err != nil {
		return nil, ListProxiesOutput{}, fmt.Errorf("proxies.List: %w", err)
	}

	nodes, err := t.nodes.List(ctx)
	if err != nil {
		return nil, ListProxiesOutput{}, fmt.Errorf("nodes.List: %w", err)
	}

	mirrored, err := t.svc.ListMirroredProviders(ctx)
	if err != nil {
		return nil, ListProxiesOutput{}, fmt.Errorf("proxies.ListMirroredProviders: %w", err)
	}

	outProxies := make([]ProxyOut, 0, len(list))
	for _, p := range list {
		outProxies = append(outProxies, proxyToOut(p, in.ShowPassword))
	}

	outNodes := make([]ProxyNodeOption, 0, len(nodes))
	for _, n := range nodes {
		outNodes = append(outNodes, ProxyNodeOption{
			ID:           n.ID,
			Name:         n.Name,
			PanelBaseURL: n.PanelBaseURL,
		})
	}

	outMirrored := make([]MirroredProviderOptionOut, 0, len(mirrored))
	for _, m := range mirrored {
		label := "All (base)"
		if m.UserName != "" {
			label = m.UserName
		}

		outMirrored = append(outMirrored, MirroredProviderOptionOut{
			ConfigID:    m.ConfigID,
			UserID:      m.UserID,
			UserName:    m.UserName,
			ConfigLabel: label,
			Name:        m.Name,
			URL:         m.URL,
		})
	}

	return nil, ListProxiesOutput{
		Proxies:           outProxies,
		Nodes:             outNodes,
		MirroredProviders: outMirrored,
	}, nil
}

// ---- save_proxy -------------------------------------------------------------

type SaveProxyInput struct {
	ID            int64                   `json:"id,omitempty" jsonschema:"Existing proxy ID to update; omit or pass 0 to create a new proxy."`
	Name          string                  `json:"name" jsonschema:"Unique proxy display name (1-64 characters)."`
	URL           string                  `json:"url,omitempty" jsonschema:"Outbound proxy URL without credentials (http://, https://, socks5://, or socks5h://; SOCKS5 requires explicit host:port). Required on create; omit on update to preserve stored URL."`
	Username      *string                 `json:"username,omitempty" jsonschema:"Optional proxy authentication username. Omit on update to preserve stored username; pass empty string to clear."`
	Password      *string                 `json:"password,omitempty" jsonschema:"Optional proxy authentication password. Omit on update to preserve stored password; pass empty string to clear."`
	Enabled       *bool                   `json:"enabled,omitempty" jsonschema:"Whether routing through this proxy is active (defaults to true on create; preserves existing state when omitted on update)."`
	NodeIDs       []int64                 `json:"node_ids,omitempty" jsonschema:"3x-ui node IDs from subgen_list_proxies to route through this proxy. Providing this array replaces all node bindings for this proxy; pass [] to clear; omit on update to preserve existing bindings."`
	RuleProviders []RuleProviderTargetDTO `json:"rule_providers,omitempty" jsonschema:"Mirrored external rule-providers ({config_id, name}) from subgen_list_proxies to fetch through this proxy. Providing this array replaces all rule-provider bindings; pass [] to clear; omit on update to preserve existing bindings."`
}

type SaveProxyOutput struct {
	Created bool     `json:"created"`
	Proxy   ProxyOut `json:"proxy"`
}

func (t *Tools) SaveProxy(ctx context.Context, _ *mcp.CallToolRequest, in SaveProxyInput) (*mcp.CallToolResult, SaveProxyOutput, error) {
	created := in.ID <= 0

	var prev *entity.OutboundProxy

	needPrev := !created && (strings.TrimSpace(in.URL) == "" || in.Username == nil || in.Password == nil || in.Enabled == nil || in.NodeIDs == nil || in.RuleProviders == nil)
	if needPrev {
		got, err := t.svc.Get(ctx, in.ID)
		if err != nil {
			return nil, SaveProxyOutput{}, mapProxyError(err)
		}

		prev = &got
	}

	rawURL, err := resolveSaveURL(in, prev)
	if err != nil {
		return nil, SaveProxyOutput{}, mapProxyError(err)
	}

	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	} else if prev != nil {
		enabled = prev.Enabled
	}

	var nodeIDs []int64
	if in.NodeIDs != nil {
		nodeIDs = in.NodeIDs
	} else if prev != nil {
		nodeIDs = prev.NodeIDs
	}

	var ruleProviders []entity.RuleProviderTarget
	if in.RuleProviders != nil {
		ruleProviders = make([]entity.RuleProviderTarget, 0, len(in.RuleProviders))
		for _, rp := range in.RuleProviders {
			ruleProviders = append(ruleProviders, entity.RuleProviderTarget{
				ConfigID: rp.ConfigID,
				Name:     strings.TrimSpace(rp.Name),
			})
		}
	} else if prev != nil {
		ruleProviders = prev.RuleProviders
	}

	id, err := t.svc.Save(ctx, entity.OutboundProxy{
		ID:            in.ID,
		Name:          strings.TrimSpace(in.Name),
		URL:           rawURL,
		Enabled:       enabled,
		NodeIDs:       nodeIDs,
		RuleProviders: ruleProviders,
	})
	if err != nil {
		return nil, SaveProxyOutput{}, mapProxyError(err)
	}

	saved, err := t.svc.Get(ctx, id)
	if err != nil {
		return nil, SaveProxyOutput{}, fmt.Errorf("proxies.Get saved: %w", err)
	}

	return nil, SaveProxyOutput{
		Created: created,
		Proxy:   proxyToOut(saved, false),
	}, nil
}

func resolveSaveURL(in SaveProxyInput, prev *entity.OutboundProxy) (string, error) {
	var prevBase, prevUser, prevPass string
	if prev != nil {
		prevBase, prevUser, prevPass = netproxy.SplitURL(prev.URL)
	}

	baseURL := prevBase
	user := prevUser
	pass := prevPass

	if trimmed := strings.TrimSpace(in.URL); trimmed != "" {
		inBase, inUser, inPass := netproxy.SplitURL(trimmed)

		// Never silently forward a stored password to a modified proxy endpoint.
		if prev != nil && prevPass != "" && in.Password == nil && inPass == "" && !netproxy.SameEndpoint(inBase, prevBase) {
			return "", entity.ErrValidationProxyPasswordRequired
		}

		baseURL = inBase

		if inUser != "" {
			user = inUser
		}

		if inPass != "" {
			pass = inPass
		}
	}

	if in.Username != nil {
		user = *in.Username
	}

	if in.Password != nil {
		pass = *in.Password
	}

	composed, err := netproxy.ComposeURL(baseURL, user, pass)
	if err != nil {
		return "", entity.ErrValidationProxyURL
	}

	return composed, nil
}

// ---- delete_proxy -----------------------------------------------------------

type DeleteProxyInput struct {
	ID int64 `json:"id" jsonschema:"Numeric outbound proxy ID to delete (from subgen_list_proxies)."`
}

type DeleteProxyOutput struct {
	Deleted bool  `json:"deleted"`
	ID      int64 `json:"id"`
}

func (t *Tools) DeleteProxy(ctx context.Context, _ *mcp.CallToolRequest, in DeleteProxyInput) (*mcp.CallToolResult, DeleteProxyOutput, error) {
	if err := t.svc.Delete(ctx, in.ID); err != nil {
		return nil, DeleteProxyOutput{}, mapProxyError(err)
	}

	return nil, DeleteProxyOutput{Deleted: true, ID: in.ID}, nil
}

// ---- test_proxy -------------------------------------------------------------

type TestProxyInput struct {
	ID       *int64  `json:"id,omitempty" jsonschema:"Existing saved proxy ID from subgen_list_proxies to probe using its stored URL and credentials. Specify exactly one of id or url."`
	URL      *string `json:"url,omitempty" jsonschema:"Candidate outbound proxy URL (http://, https://, socks5://, socks5h://) to probe without saving. Specify exactly one of id or url."`
	Username string  `json:"username,omitempty" jsonschema:"Optional proxy username used when probing by url."`
	Password string  `json:"password,omitempty" jsonschema:"Optional proxy password used when probing by url."`
}

type TestProxyOutput struct {
	OK          bool   `json:"ok"`
	RedactedURL string `json:"redacted_url"`
	LatencyMS   *int64 `json:"latency_ms,omitempty"`
	Error       string `json:"error,omitempty"`
}

func (t *Tools) TestProxy(ctx context.Context, _ *mcp.CallToolRequest, in TestProxyInput) (*mcp.CallToolResult, TestProxyOutput, error) {
	hasID := in.ID != nil && *in.ID > 0
	hasURL := in.URL != nil && strings.TrimSpace(*in.URL) != ""

	if hasID == hasURL {
		return nil, TestProxyOutput{}, mcpserver.ValidationError("specify exactly one of id or url", nil)
	}

	var rawURL string

	if hasID {
		got, err := t.svc.Get(ctx, *in.ID)
		if err != nil {
			return nil, TestProxyOutput{}, mapProxyError(err)
		}

		rawURL = got.URL
	} else {
		var err error

		rawURL, err = netproxy.ComposeURL(*in.URL, in.Username, in.Password)
		if err != nil {
			return nil, TestProxyOutput{}, mapProxyError(entity.ErrValidationProxyURL)
		}
	}

	latency, err := t.svc.Test(ctx, rawURL)
	if err != nil {
		if errors.Is(err, entity.ErrValidationProxyURL) {
			return nil, TestProxyOutput{}, mapProxyError(err)
		}

		return nil, TestProxyOutput{
			OK:          false,
			RedactedURL: netproxy.RedactURL(rawURL),
			Error:       err.Error(),
		}, nil
	}

	ms := latency.Milliseconds()

	return nil, TestProxyOutput{
		OK:          true,
		RedactedURL: netproxy.RedactURL(rawURL),
		LatencyMS:   &ms,
	}, nil
}

func mapProxyError(err error) error {
	switch {
	case errors.Is(err, entity.ErrProxyNotFound), errors.Is(err, sql.ErrNoRows):
		return mcpserver.NotFoundError("outbound proxy not found; call subgen_list_proxies to discover valid proxy IDs")
	case errors.Is(err, entity.ErrProxyNameTaken):
		return mcpserver.ConflictError("an outbound proxy with this name already exists; call subgen_list_proxies to inspect existing proxies")
	case errors.Is(err, entity.ErrValidationProxyName):
		return mcpserver.ValidationError("proxy name is required and must be at most 64 characters", nil)
	case errors.Is(err, entity.ErrValidationProxyURL):
		return mcpserver.ValidationError("invalid proxy URL; use http://, https://, socks5://, or socks5h:// with host and port (port required for SOCKS5)", nil)
	case errors.Is(err, entity.ErrValidationProxyTarget):
		return mcpserver.ValidationError("one or more node_ids or rule_providers do not exist (or are not external mirrored providers); call subgen_list_proxies to inspect valid targets", nil)
	case errors.Is(err, entity.ErrValidationProxyPasswordRequired):
		return mcpserver.ValidationError("changing proxy address on a proxy with a saved password requires explicitly passing password (or empty string to clear)", nil)
	default:
		return err
	}
}
