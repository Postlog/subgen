// Package mirrors registers the 3 rule-provider inspection, probing, and mirror refresh
// MCP tools (list_mirrored_providers, check_rule_provider, refresh_rule_mirrors).
package mirrors

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/postlog/subgen/internal/entity"
	mcpserver "github.com/postlog/subgen/internal/mcp/server"
	"github.com/postlog/subgen/internal/mihomo"
	"github.com/postlog/subgen/internal/netproxy"
	"github.com/postlog/subgen/internal/utils"
)

// Tools groups all rule-provider and mirror MCP handlers.
type Tools struct {
	mirror     mirrorService
	checker    providerChecker
	proxies    proxyResolver
	publicBase string
}

// New constructs the mirrors MCP toolset.
func New(mirror mirrorService, checker providerChecker, proxies proxyResolver, publicBase string) *Tools {
	return &Tools{mirror: mirror, checker: checker, proxies: proxies, publicBase: publicBase}
}

// Register adds all 3 rule-provider/mirror tools to the MCP server.
func (t *Tools) Register(s *mcp.Server) {
	mcpserver.AddScopedTool(
		s,
		&mcp.Tool{
			Name:        "subgen_list_mirrored_providers",
			Description: "List configured mirrored rule-providers with their public mirror URLs and on-disk cache freshness state.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "List mirrored rule providers",
				ReadOnlyHint:    true,
				DestructiveHint: utils.Ptr(false),
				IdempotentHint:  true,
				OpenWorldHint:   utils.Ptr(false),
			},
		},
		entity.MCPScopeRead,
		t.ListMirroredProviders,
	)

	mcpserver.AddScopedTool(
		s,
		&mcp.Tool{
			Name:        "subgen_check_rule_provider",
			Description: "Probe an upstream rule-provider URL for reachability and format validity (mrs, yaml, text) without persisting anything. Non-public/private IPs are blocked.",
			InputSchema: mcpserver.InputSchemaFor[CheckProviderInput](
				mcpserver.SetEnum([]string{"format"}, mihomo.RuleProviderFormats()...),
			),
			Annotations: &mcp.ToolAnnotations{
				Title:           "Check rule provider URL",
				ReadOnlyHint:    true,
				DestructiveHint: utils.Ptr(false),
				IdempotentHint:  true,
				OpenWorldHint:   utils.Ptr(true),
			},
		},
		entity.MCPScopeWrite,
		t.CheckRuleProvider,
	)

	mcpserver.AddScopedTool(
		s,
		&mcp.Tool{
			Name:        "subgen_refresh_rule_mirrors",
			Description: "Trigger a mirror refresh pass over due (or forced) rule-providers, optionally filtered by config_id and/or provider_name.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Refresh rule mirrors",
				DestructiveHint: utils.Ptr(false),
				IdempotentHint:  true,
				OpenWorldHint:   utils.Ptr(true),
			},
		},
		entity.MCPScopeWrite,
		t.RefreshRuleMirrors,
	)
}

// ---- list_mirrored_providers ------------------------------------------------

type ListMirrorsInput struct {
	ConfigID *int64 `json:"config_id,omitempty" jsonschema:"Optional Mihomo config_id filter (from subgen_get_mihomo_config or subgen_list_mihomo_custom_configs); omit to list all configs."`
}

type MirroredProviderOut struct {
	ConfigID         int64  `json:"config_id"`
	UserID           *int64 `json:"user_id,omitempty"`
	UserName         string `json:"user_name,omitempty"`
	Name             string `json:"name"`
	Behavior         string `json:"behavior"`
	Format           string `json:"format"`
	URL              string `json:"url"`
	File             string `json:"file"`
	PublicURL        string `json:"public_url"`
	MirrorInterval   int    `json:"mirror_interval"`
	Cached           bool   `json:"cached"`
	SizeBytes        *int64 `json:"size_bytes,omitempty"`
	LastModified     *int64 `json:"last_modified,omitempty"`
	AgeSeconds       *int64 `json:"age_seconds,omitempty"`
	Stale            bool   `json:"stale"`
	RecentErrorState bool   `json:"recent_error_state"`
}

type ListMirrorsOutput struct {
	CatalogRevision int64                 `json:"catalog_revision"`
	Providers       []MirroredProviderOut `json:"providers"`
}

func (t *Tools) ListMirroredProviders(ctx context.Context, _ *mcp.CallToolRequest, in ListMirrorsInput) (*mcp.CallToolResult, ListMirrorsOutput, error) {
	items, rev, err := t.mirror.InspectMirrors(ctx, t.publicBase, in.ConfigID)
	if err != nil {
		return nil, ListMirrorsOutput{}, fmt.Errorf("mirror.InspectMirrors: %w", err)
	}

	out := make([]MirroredProviderOut, 0, len(items))
	for _, it := range items {
		row := MirroredProviderOut{
			ConfigID:         it.ConfigID,
			UserID:           it.UserID,
			UserName:         it.UserName,
			Name:             it.Name,
			Behavior:         it.Behavior,
			Format:           it.Format,
			URL:              it.URL,
			File:             it.File,
			PublicURL:        it.PublicURL,
			MirrorInterval:   it.MirrorInterval,
			Cached:           it.Cached,
			Stale:            it.Stale,
			RecentErrorState: it.RecentErrorState,
		}

		if it.Cached {
			row.SizeBytes = utils.Ptr(it.SizeBytes)
			row.LastModified = utils.Ptr(it.LastModified)
			row.AgeSeconds = utils.Ptr(it.AgeSeconds)
		}

		out = append(out, row)
	}

	return nil, ListMirrorsOutput{
		CatalogRevision: rev,
		Providers:       out,
	}, nil
}

// ---- check_rule_provider ----------------------------------------------------

type CheckProviderInput struct {
	URL      string  `json:"url" jsonschema:"Public HTTP(S) upstream URL of the rule-provider to probe (private/loopback IPs are blocked on direct fetches)."`
	Format   string  `json:"format" jsonschema:"Expected Mihomo rule-provider format: mrs, yaml, or text."`
	ProxyIDs []int64 `json:"proxy_ids,omitempty" jsonschema:"Optional outbound proxy IDs from subgen_list_proxies to route this probe through (one enabled proxy is picked uniformly at random). Pass [] to force direct."`
	ConfigID *int64  `json:"config_id,omitempty" jsonschema:"Optional Mihomo config_id paired with name to resolve saved outbound proxies for an existing mirrored provider when proxy_ids is omitted."`
	Name     string  `json:"name,omitempty" jsonschema:"Optional rule-provider name paired with config_id to resolve saved outbound proxies when proxy_ids is omitted."`
}

type CheckProviderOutput struct {
	OK        bool   `json:"ok"`
	Outcome   string `json:"outcome"`
	Status    int    `json:"status,omitempty"`
	SizeBytes int    `json:"size_bytes,omitempty"`
	Detail    string `json:"detail,omitempty"`
}

func (t *Tools) CheckRuleProvider(ctx context.Context, _ *mcp.CallToolRequest, in CheckProviderInput) (*mcp.CallToolResult, CheckProviderOutput, error) {
	format := strings.ToLower(strings.TrimSpace(in.Format))
	switch format {
	case "mrs", "yaml", "text":
	default:
		return nil, CheckProviderOutput{}, mcpserver.ValidationError("format must be one of: mrs, yaml, text", nil)
	}

	checkCtx := ctx

	if t.proxies != nil {
		if in.ProxyIDs != nil {
			urls, err := t.proxies.EnabledURLsByIDs(ctx, in.ProxyIDs)
			if err != nil {
				return nil, CheckProviderOutput{}, fmt.Errorf("proxies.EnabledURLsByIDs: %w", err)
			}

			checkCtx = netproxy.WithProxyURL(ctx, netproxy.PickRandom(urls))
		} else if in.ConfigID != nil && *in.ConfigID > 0 && strings.TrimSpace(in.Name) != "" {
			urls, err := t.proxies.EnabledURLsByRuleProvider(ctx, *in.ConfigID, strings.TrimSpace(in.Name))
			if err != nil {
				return nil, CheckProviderOutput{}, fmt.Errorf("proxies.EnabledURLsByRuleProvider: %w", err)
			}

			checkCtx = netproxy.WithProxyURL(ctx, netproxy.PickRandom(urls))
		}
	}

	res := t.checker.Check(checkCtx, strings.TrimSpace(in.URL), format)

	return nil, CheckProviderOutput{
		OK:        res.Outcome == entity.RulesetCheckOK,
		Outcome:   outcomeString(res.Outcome),
		Status:    res.Status,
		SizeBytes: res.Size,
		Detail:    res.Detail,
	}, nil
}

func outcomeString(o entity.RulesetCheckOutcome) string {
	switch o {
	case entity.RulesetCheckOK:
		return "ok"
	case entity.RulesetCheckHTTPError:
		return "http_error"
	case entity.RulesetCheckEmpty:
		return "empty"
	case entity.RulesetCheckFormatMismatch:
		return "format_mismatch"
	default:
		return "unreachable"
	}
}

// ---- refresh_rule_mirrors ---------------------------------------------------

type RefreshMirrorsInput struct {
	Force        bool   `json:"force,omitempty" jsonschema:"When true, re-download matching mirrored providers immediately even if their cache is still fresh."`
	ConfigID     *int64 `json:"config_id,omitempty" jsonschema:"Optional Mihomo config_id filter; omit to consider providers across all configs."`
	ProviderName string `json:"provider_name,omitempty" jsonschema:"Optional exact rule-provider name filter; omit to refresh all matching providers."`
}

type RefreshMirrorResultOut struct {
	ConfigID   int64  `json:"config_id"`
	Name       string `json:"name"`
	File       string `json:"file"`
	Status     string `json:"status"`
	SizeBytes  *int64 `json:"size_bytes,omitempty"`
	Error      string `json:"error,omitempty"`
	DurationMS int64  `json:"duration_ms"`
}

type RefreshMirrorsOutput struct {
	Total        int                      `json:"total"`
	Refreshed    int                      `json:"refreshed"`
	SkippedFresh int                      `json:"skipped_fresh"`
	Failed       int                      `json:"failed"`
	Results      []RefreshMirrorResultOut `json:"results"`
}

func (t *Tools) RefreshRuleMirrors(ctx context.Context, _ *mcp.CallToolRequest, in RefreshMirrorsInput) (*mcp.CallToolResult, RefreshMirrorsOutput, error) {
	results, err := t.mirror.Refresh(ctx, entity.MirrorRefreshOptions{
		Force:        in.Force,
		ConfigID:     in.ConfigID,
		ProviderName: strings.TrimSpace(in.ProviderName),
	})
	if err != nil {
		return nil, RefreshMirrorsOutput{}, fmt.Errorf("mirror.Refresh: %w", err)
	}

	out := RefreshMirrorsOutput{
		Total:   len(results),
		Results: make([]RefreshMirrorResultOut, 0, len(results)),
	}

	for _, r := range results {
		row := RefreshMirrorResultOut{
			ConfigID:   r.ConfigID,
			Name:       r.Name,
			File:       r.File,
			Status:     r.Status,
			Error:      r.Error,
			DurationMS: r.DurationMS,
		}

		switch r.Status {
		case "refreshed":
			out.Refreshed++
			row.SizeBytes = utils.Ptr(r.SizeBytes)
		case "skipped_fresh":
			out.SkippedFresh++
			row.SizeBytes = utils.Ptr(r.SizeBytes)
		case "failed":
			out.Failed++
		}

		out.Results = append(out.Results, row)
	}

	return nil, out, nil
}
