// Package mihomo registers the 8 Mihomo configuration MCP tools (get_mihomo_schema,
// list_mihomo_custom_configs, get_mihomo_config, validate_mihomo_config, save_mihomo_config,
// patch_mihomo_config, create_mihomo_custom_config, delete_mihomo_custom_config).
package mihomo

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/postlog/subgen/internal/entity"
	mcpserver "github.com/postlog/subgen/internal/mcp/server"
	"github.com/postlog/subgen/internal/mihomo"
	"github.com/postlog/subgen/internal/service/mihomocfg"
	"github.com/postlog/subgen/internal/utils"
)

// Tools groups all Mihomo configuration MCP handlers.
type Tools struct {
	svc mihomoConfigService
}

// New constructs the Mihomo MCP toolset.
func New(svc mihomoConfigService) *Tools { return &Tools{svc: svc} }

// Register adds all 8 Mihomo configuration tools to the MCP server.
func (t *Tools) Register(s *mcp.Server) {
	mcpserver.AddScopedTool(
		s,
		&mcp.Tool{
			Name:        "subgen_get_mihomo_schema",
			Description: "Return the full Mihomo configuration catalog: policy actions, rule-provider behaviors/formats, proxy-group types, rule types, and reserved generated keys.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Get Mihomo config schema",
				ReadOnlyHint:    true,
				DestructiveHint: utils.Ptr(false),
				IdempotentHint:  true,
				OpenWorldHint:   utils.Ptr(false),
			},
		},
		entity.MCPScopeRead,
		t.GetMihomoSchema,
	)

	mcpserver.AddScopedTool(
		s,
		&mcp.Tool{
			Name:        "subgen_list_mihomo_custom_configs",
			Description: "List base Mihomo config status/revision and all users who have a personal custom Mihomo config.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "List Mihomo custom configs",
				ReadOnlyHint:    true,
				DestructiveHint: utils.Ptr(false),
				IdempotentHint:  true,
				OpenWorldHint:   utils.Ptr(false),
			},
		},
		entity.MCPScopeRead,
		t.ListMihomoCustomConfigs,
	)

	mcpserver.AddScopedTool(
		s,
		&mcp.Tool{
			Name:        "subgen_get_mihomo_config",
			Description: "Get the base Mihomo config (user_id omitted) or a user's personal custom config (optionally falling back to base).",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Get Mihomo config",
				ReadOnlyHint:    true,
				DestructiveHint: utils.Ptr(false),
				IdempotentHint:  true,
				OpenWorldHint:   utils.Ptr(false),
			},
		},
		entity.MCPScopeRead,
		t.GetMihomoConfig,
	)

	cfgSchemaOpts := mihomoConfigSchemaOpts()

	mcpserver.AddScopedTool(
		s,
		&mcp.Tool{
			Name:        "subgen_validate_mihomo_config",
			Description: "Dry-run full Mihomo configuration validation without saving. Returns structured errors (YAML syntax, generated keys, groups, member order, cycles, rules, providers, DB inbound/alias conflicts), non-blocking warnings (MATCH reachability, PASS + udp=false leak paths), and infos (hidden YAML entities synthesized by the renderer: hidden GLOBAL, static alias wrappers, direct inbound rule wrappers, generated UDP guards).",
			InputSchema: mcpserver.InputSchemaFor[ValidateConfigInput](cfgSchemaOpts...),
			Annotations: &mcp.ToolAnnotations{
				Title:           "Validate Mihomo config",
				ReadOnlyHint:    true,
				DestructiveHint: utils.Ptr(false),
				IdempotentHint:  true,
				OpenWorldHint:   utils.Ptr(false),
			},
		},
		entity.MCPScopeRead,
		t.ValidateMihomoConfig,
	)

	mcpserver.AddScopedTool(
		s,
		&mcp.Tool{
			Name:        "subgen_save_mihomo_config",
			Description: "Atomically replace the base Mihomo config (user_id omitted) or a user's custom config, optionally guarded by expected_revision for optimistic locking.",
			InputSchema: mcpserver.InputSchemaFor[SaveConfigInput](cfgSchemaOpts...),
			Annotations: &mcp.ToolAnnotations{
				Title:           "Save Mihomo config",
				IdempotentHint:  true,
				DestructiveHint: utils.Ptr(true),
				OpenWorldHint:   utils.Ptr(false),
			},
		},
		entity.MCPScopeWrite,
		t.SaveMihomoConfig,
	)

	mcpserver.AddScopedTool(
		s,
		&mcp.Tool{
			Name:        "subgen_patch_mihomo_config",
			Description: "Partially update specific fields of the base (user_id omitted) or a user's custom Mihomo config (omitted fields are preserved), optionally guarded by expected_revision. IMPORTANT: Providing groups, rules, providers, or inbound_aliases replaces that entire array (no element-level merge); fetch current config first with subgen_get_mihomo_config.",
			InputSchema: mcpserver.InputSchemaFor[PatchConfigInput](cfgSchemaOpts...),
			Annotations: &mcp.ToolAnnotations{
				Title:           "Patch Mihomo config",
				IdempotentHint:  true,
				DestructiveHint: utils.Ptr(true),
				OpenWorldHint:   utils.Ptr(false),
			},
		},
		entity.MCPScopeWrite,
		t.PatchMihomoConfig,
	)

	mcpserver.AddScopedTool(
		s,
		&mcp.Tool{
			Name:        "subgen_create_mihomo_custom_config",
			Description: "Create a personal custom Mihomo config for a user by cloning the current base config.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Create custom Mihomo config",
				DestructiveHint: utils.Ptr(false),
				OpenWorldHint:   utils.Ptr(false),
			},
		},
		entity.MCPScopeWrite,
		t.CreateMihomoCustomConfig,
	)

	mcpserver.AddScopedTool(
		s,
		&mcp.Tool{
			Name:        "subgen_delete_mihomo_custom_config",
			Description: "Delete a user's personal custom Mihomo config so their subscription reverts to the base config.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Delete custom Mihomo config",
				IdempotentHint:  true,
				DestructiveHint: utils.Ptr(true),
				OpenWorldHint:   utils.Ptr(false),
			},
		},
		entity.MCPScopeWrite,
		t.DeleteMihomoCustomConfig,
	)
}

func mihomoConfigSchemaOpts() []mcpserver.SchemaOption {
	policyKinds := make([]string, 0, len(mihomo.BuiltinPolicyKinds())+2)
	for _, k := range mihomo.BuiltinPolicyKinds() {
		policyKinds = append(policyKinds, string(k))
	}

	policyKinds = append(policyKinds, string(mihomo.PolicyInbound), string(mihomo.PolicyGroup))

	groupTypes := make([]string, 0, len(mihomo.ProxyGroupTypeCatalog()))
	for gt := range mihomo.ProxyGroupTypeCatalog() {
		groupTypes = append(groupTypes, gt.String())
	}

	slices.Sort(groupTypes)

	ruleTypes := make([]string, 0, len(mihomo.RuleTypeCatalog()))
	for rt := range mihomo.RuleTypeCatalog() {
		ruleTypes = append(ruleTypes, rt.String())
	}

	slices.Sort(ruleTypes)

	ruleTypeEnum := make([]any, len(ruleTypes))
	matcherTypeEnum := make([]any, 0, len(ruleTypes))

	for i, rt := range ruleTypes {
		ruleTypeEnum[i] = rt
		if !mihomo.RuleType(rt).IsMatch() && !mihomo.RuleType(rt).TakesProvider() {
			matcherTypeEnum = append(matcherTypeEnum, rt)
		}
	}

	sources := mihomo.RuleProviderSources()
	slices.Sort(sources)

	return []mcpserver.SchemaOption{
		mcpserver.SetEnum([]string{"groups", "type"}, groupTypes...),
		mcpserver.SetEnum([]string{"groups", "members", "kind"}, policyKinds...),
		mcpserver.SetMin([]string{"groups", "interval"}, 1),
		mcpserver.SetMin([]string{"groups", "tolerance"}, 0),
		mcpserver.SetEnum([]string{"rules", "type"}, ruleTypes...),
		mcpserver.SetEnum([]string{"rules", "target", "kind"}, policyKinds...),
		func(root *jsonschema.Schema) {
			children := mcpserver.WalkPath(root, "rules", "children")
			children.Items = &jsonschema.Schema{
				Type:        "object",
				Description: "Nested sub-rule inside a logical rule (AND/OR/NOT). Same fields as a rule except no target.",
				Required:    []string{"type"},
				Properties: map[string]*jsonschema.Schema{
					"type": {
						Type:        "string",
						Enum:        ruleTypeEnum,
						Description: "Sub-rule match type from subgen_get_mihomo_schema (e.g. DOMAIN-SUFFIX, DST-PORT, NETWORK, AND, OR, NOT).",
					},
					"value": {
						Type:        "string",
						Description: "Match argument for non-logical, non-RULE-SET sub-rules (e.g. example.com, 443, udp).",
					},
					"provider_idx": {
						Type:        "integer",
						Minimum:     utils.Ptr(0.0),
						Description: "0-based index into providers array (required when type=RULE-SET).",
					},
					"no_resolve": {
						Type:        "boolean",
						Description: "Skip DNS resolution for IP-based sub-rules (IP-CIDR, GEOIP, etc.).",
					},
					"children": {
						Type:        "array",
						Description: "Further nested sub-rules when this sub-rule is logical (AND/OR/NOT, max depth 8).",
						Items:       &jsonschema.Schema{Type: "object"},
					},
				},
			}

			matchers := mcpserver.WalkPath(root, "providers", "matchers")
			matchers.Items = &jsonschema.Schema{
				Type:        "object",
				Description: "Target-less classical matcher inside an authored rule-provider (leaf or logical AND/OR/NOT; MATCH and RULE-SET are forbidden).",
				Required:    []string{"type"},
				Properties: map[string]*jsonschema.Schema{
					"type": {
						Type:        "string",
						Enum:        matcherTypeEnum,
						Description: "Matcher rule type from subgen_get_mihomo_schema (all types except MATCH and RULE-SET).",
					},
					"value": {
						Type:        "string",
						Description: "Match value for leaf matchers (e.g. example.com, 10.0.0.0/8, 443). Omit for AND/OR/NOT.",
					},
					"no_resolve": {
						Type:        "boolean",
						Description: "Append no-resolve for IP-based matchers.",
					},
					"children": {
						Type:        "array",
						Description: "Nested matchers for logical AND/OR/NOT nodes.",
						Items:       &jsonschema.Schema{Type: "object"},
					},
				},
			}
		},
		mcpserver.SetEnum([]string{"providers", "source"}, sources...),
		mcpserver.SetEnum([]string{"providers", "behavior"}, mihomo.RuleProviderBehaviors()...),
		mcpserver.SetEnum([]string{"providers", "format"}, mihomo.RuleProviderFormats()...),
		mcpserver.SetMin([]string{"providers", "interval"}, 1),
		mcpserver.SetMin([]string{"providers", "mirror_interval"}, 0),
		mcpserver.SetMin([]string{"profile_update_interval"}, 1),
		mcpserver.SetMin([]string{"proxies_interval"}, 1),
	}
}

// ---- shared wire DTOs (snake_case) ------------------------------------------

type PolicyRefDTO struct {
	Kind      string `json:"kind" jsonschema:"Routing policy kind: direct, reject, reject-drop, reject-no-drop, pass, inbound (requires inbound_id), or group (requires group_idx)."`
	InboundID *int64 `json:"inbound_id,omitempty" jsonschema:"Registered inbound ID from subgen_list_nodes (required when kind=inbound)."`
	GroupIdx  *int   `json:"group_idx,omitempty" jsonschema:"0-based index into the groups array (required when kind=group). Recompute if groups are inserted, deleted, or reordered."`
}

type GroupMemberDTO struct {
	Kind      string `json:"kind" jsonschema:"Member policy kind: direct, reject, reject-drop, reject-no-drop, pass, inbound (requires inbound_id), or group (requires group_idx)."`
	InboundID *int64 `json:"inbound_id,omitempty" jsonschema:"Registered inbound ID from subgen_list_nodes (required when kind=inbound)."`
	GroupIdx  *int   `json:"group_idx,omitempty" jsonschema:"0-based index into the groups array (required when kind=group)."`
	Alias     string `json:"alias,omitempty" jsonschema:"Optional per-group-member display name override for an inbound (shadows inbound_aliases only inside this group)."`
	Default   bool   `json:"default,omitempty" jsonschema:"Mark this member as the default-selected choice on a select group (at most one per select group; forbidden on other group types)."`
}

type GroupDTO struct {
	Name      string           `json:"name" jsonschema:"Unique proxy-group name rendered in Mihomo YAML."`
	Type      string           `json:"type" jsonschema:"Proxy-group strategy: select, url-test, fallback, load-balance, or relay."`
	URL       string           `json:"url,omitempty" jsonschema:"Health-check probe URL for url-test, fallback, and load-balance groups."`
	Interval  *int             `json:"interval,omitempty" jsonschema:"Health-check interval in seconds (>= 1, for health-checked groups)."`
	Tolerance *int             `json:"tolerance,omitempty" jsonschema:"Latency switching tolerance in milliseconds (>= 0, for url-test groups)."`
	Lazy      *bool            `json:"lazy,omitempty" jsonschema:"Defer health checks until the group is actively used."`
	Hidden    bool             `json:"hidden,omitempty" jsonschema:"Hide this proxy-group in clients that honor Mihomo's hidden: true (defaults to false). Useful for automatic fallback or relay helper groups."`
	Members   []GroupMemberDTO `json:"members" jsonschema:"Ordered list of group members (proxies, nested groups, or built-in actions). In ordered groups (select, fallback, relay), nested groups, pass, reject-drop, and reject-no-drop must precede all inbounds; direct and reject may appear in any order."`
}

type RuleDTO struct {
	Type        string           `json:"type" jsonschema:"Mihomo rule type from subgen_get_mihomo_schema (e.g. DOMAIN-SUFFIX, IP-CIDR, DST-PORT, NETWORK, RULE-SET, AND, OR, NOT, MATCH). Top-level MATCH is allowed at any position (for example, paired with a PASS group before later rules)."`
	Value       *string          `json:"value,omitempty" jsonschema:"Rule match value in Mihomo syntax (e.g. example.com, 10.0.0.0/8, 443, udp). Omit for MATCH, RULE-SET, and logical rules."`
	ProviderIdx *int             `json:"provider_idx,omitempty" jsonschema:"0-based index into the providers array (required when type=RULE-SET). Recompute if providers change order."`
	NoResolve   *bool            `json:"no_resolve,omitempty" jsonschema:"Append no-resolve to IP-based rules (IP-CIDR, IP-CIDR6, GEOIP, etc.) to avoid DNS lookups."`
	Target      *PolicyRefDTO    `json:"target,omitempty" jsonschema:"Routing destination policy (required on top-level rules)."`
	Children    []map[string]any `json:"children,omitempty" jsonschema:"Nested sub-rules for logical rules (AND/OR/NOT, max depth 8). Each child has the same shape as a rule without target."`
}

type ProviderDTO struct {
	Name           string           `json:"name" jsonschema:"Unique rule-provider name referenced by RULE-SET via its 0-based provider_idx (must not be . or .. or contain /, \\, ,, or control characters)."`
	Source         string           `json:"source,omitempty" jsonschema:"Rule-provider source: external (default, fetched from url) or authored (inline classical matchers served live by subgen per subscription token)."`
	Behavior       string           `json:"behavior,omitempty" jsonschema:"Mihomo rule-provider behavior for source=external: domain, ipcidr, or classical (fixed to classical when source=authored)."`
	Format         string           `json:"format,omitempty" jsonschema:"Mihomo rule-provider file format for source=external: mrs, yaml, or text (fixed to text when source=authored)."`
	URL            string           `json:"url,omitempty" jsonschema:"Upstream HTTP(S) URL of the rule-provider list (required when source=external; must be empty when source=authored)."`
	Interval       int              `json:"interval" jsonschema:"Client-side Mihomo update interval in seconds (>= 1)."`
	Mirror         bool             `json:"mirror,omitempty" jsonschema:"When true on source=external, subgen mirrors this provider locally and rewrites the subscription URL to subgen's mirror endpoint."`
	MirrorInterval int              `json:"mirror_interval,omitempty" jsonschema:"Server-side mirror refresh interval in seconds (>= 0; 0 uses default 24h TTL) when mirror=true on source=external."`
	ProxyIDs       []int64          `json:"proxy_ids,omitempty" jsonschema:"Optional outbound proxy IDs from subgen_list_proxies used to fetch this provider when source=external and mirror=true. Omit to preserve existing bindings; pass [] to clear bindings and fetch directly."`
	Matchers       []map[string]any `json:"matchers,omitempty" jsonschema:"Ordered list of target-less matchers for source=authored (required and non-empty when source=authored; MATCH and RULE-SET are forbidden)."`
}

type InboundAliasDTO struct {
	InboundID int64  `json:"inbound_id" jsonschema:"Registered inbound ID from subgen_list_nodes."`
	Name      string `json:"name" jsonschema:"Config-wide custom display alias for this inbound across rendered proxies and groups."`
}

// ---- get_mihomo_schema ------------------------------------------------------

type GetSchemaInput struct{}

type SchemaActionItem struct {
	Kind              string `json:"kind"`
	Label             string `json:"label"`
	CanLiveInProvider bool   `json:"can_live_in_provider"`
}

type SchemaRuleProvider struct {
	Sources   []string `json:"sources"`
	Behaviors []string `json:"behaviors"`
	Formats   []string `json:"formats"`
}

type SchemaGroupTypeItem struct {
	Type            string   `json:"type"`
	UsesHealthCheck bool     `json:"uses_health_check"`
	UsesTolerance   bool     `json:"uses_tolerance"`
	PreservesOrder  bool     `json:"preserves_order"`
	Items           []string `json:"items"`
}

type SchemaRuleTypeItem struct {
	Type              string   `json:"type"`
	TakesProvider     bool     `json:"takes_provider"`
	SupportsNoResolve bool     `json:"supports_no_resolve"`
	IsMatch           bool     `json:"is_match"`
	IsLogical         bool     `json:"is_logical"`
	RequiresValue     bool     `json:"requires_value"`
	MinChildren       int      `json:"min_children,omitempty"`
	MaxChildren       int      `json:"max_children,omitempty"`
	ValuePattern      string   `json:"value_pattern,omitempty"`
	Destinations      []string `json:"destinations"`
}

type GetSchemaOutput struct {
	Actions      []SchemaActionItem `json:"actions"`
	RuleProvider SchemaRuleProvider `json:"rule_provider"`
	ProxyGroup   struct {
		Types []SchemaGroupTypeItem `json:"types"`
	} `json:"proxy_group"`
	Rules struct {
		Types []SchemaRuleTypeItem `json:"types"`
	} `json:"rules"`
	GeneratedKeys []string                          `json:"generated_keys"`
	Fields        map[string]mihomo.FieldConstraint `json:"fields"`
}

func (t *Tools) GetMihomoSchema(_ context.Context, _ *mcp.CallToolRequest, _ GetSchemaInput) (*mcp.CallToolResult, GetSchemaOutput, error) {
	cats := mihomo.PolicyCategories()

	catKeys := make([]string, len(cats))
	for i, c := range cats {
		catKeys[i] = string(c)
	}

	actions := make([]SchemaActionItem, 0, len(mihomo.BuiltinPolicyKinds()))
	for _, k := range mihomo.BuiltinPolicyKinds() {
		actions = append(actions, SchemaActionItem{
			Kind:              string(k),
			Label:             strings.ToUpper(string(k)),
			CanLiveInProvider: k.CanLiveInProxyProvider(),
		})
	}

	ruleTypes := make([]SchemaRuleTypeItem, 0, len(mihomo.RuleTypeCatalog()))
	for rt, opt := range mihomo.RuleTypeCatalog() {
		ruleTypes = append(ruleTypes, SchemaRuleTypeItem{
			Type:              rt.String(),
			TakesProvider:     opt.TakesProvider,
			SupportsNoResolve: opt.SupportsNoResolve,
			IsMatch:           rt.IsMatch(),
			IsLogical:         opt.Logical,
			RequiresValue:     rt.RequiresValue(),
			MinChildren:       opt.MinChildren,
			MaxChildren:       opt.MaxChildren,
			ValuePattern:      opt.ValuePattern,
			Destinations:      catKeys,
		})
	}

	sort.Slice(ruleTypes, func(i, j int) bool { return ruleTypes[i].Type < ruleTypes[j].Type })

	groupTypes := make([]SchemaGroupTypeItem, 0, len(mihomo.ProxyGroupTypeCatalog()))
	for gt, opt := range mihomo.ProxyGroupTypeCatalog() {
		groupTypes = append(groupTypes, SchemaGroupTypeItem{
			Type:            gt.String(),
			UsesHealthCheck: opt.UsesHealthCheck,
			UsesTolerance:   opt.UsesTolerance,
			PreservesOrder:  opt.PreservesOrder,
			Items:           catKeys,
		})
	}

	sort.Slice(groupTypes, func(i, j int) bool { return groupTypes[i].Type < groupTypes[j].Type })

	sources := mihomo.RuleProviderSources()
	slices.Sort(sources)

	out := GetSchemaOutput{
		Actions: actions,
		RuleProvider: SchemaRuleProvider{
			Sources:   sources,
			Behaviors: mihomo.RuleProviderBehaviors(),
			Formats:   mihomo.RuleProviderFormats(),
		},
		GeneratedKeys: mihomo.GeneratedKeys(),
		Fields:        mihomo.FieldConstraints(),
	}
	out.ProxyGroup.Types = groupTypes
	out.Rules.Types = ruleTypes

	return nil, out, nil
}

// ---- list_mihomo_custom_configs ---------------------------------------------

type ListCustomsInput struct{}

type BaseConfigMetaOut struct {
	Exists   bool  `json:"exists"`
	ConfigID int64 `json:"config_id"`
	Revision int64 `json:"revision"`
}

type CustomConfigMetaOut struct {
	UserID   int64  `json:"user_id"`
	UserName string `json:"user_name"`
	ConfigID int64  `json:"config_id"`
	Revision int64  `json:"revision"`
}

type ListCustomsOutput struct {
	Base    BaseConfigMetaOut     `json:"base"`
	Customs []CustomConfigMetaOut `json:"customs"`
}

func (t *Tools) ListMihomoCustomConfigs(ctx context.Context, _ *mcp.CallToolRequest, _ ListCustomsInput) (*mcp.CallToolResult, ListCustomsOutput, error) {
	base, customs, err := t.svc.ListCustoms(ctx)
	if err != nil {
		return nil, ListCustomsOutput{}, fmt.Errorf("mihomocfg.ListCustoms: %w", err)
	}

	out := ListCustomsOutput{
		Customs: make([]CustomConfigMetaOut, 0, len(customs)),
	}

	if base != nil {
		out.Base = BaseConfigMetaOut{
			Exists:   true,
			ConfigID: base.ConfigID,
			Revision: base.Revision,
		}
	}

	for _, c := range customs {
		var uid int64
		if c.UserID != nil {
			uid = *c.UserID
		}

		out.Customs = append(out.Customs, CustomConfigMetaOut{
			UserID:   uid,
			UserName: c.UserName,
			ConfigID: c.ConfigID,
			Revision: c.Revision,
		})
	}

	return nil, out, nil
}

// ---- get_mihomo_config ------------------------------------------------------

type GetConfigInput struct {
	UserID         *int64 `json:"user_id,omitempty" jsonschema:"Omit to load the shared base config (scope=base); set to load a user's personal custom config."`
	FallbackToBase bool   `json:"fallback_to_base,omitempty" jsonschema:"When user_id is set and the user has no personal custom config, return the base config instead of not_found."`
}

type GetConfigOutput struct {
	Scope                 string            `json:"scope"`
	ConfigID              int64             `json:"config_id"`
	UserID                *int64            `json:"user_id,omitempty"`
	Revision              int64             `json:"revision"`
	AssignedInboundIDs    []int64           `json:"assigned_inbound_ids,omitempty"`
	HideGlobal            bool              `json:"hide_global"`
	BlockUnsupportedUDP   bool              `json:"block_unsupported_udp"`
	InboundAliases        []InboundAliasDTO `json:"inbound_aliases"`
	Groups                []GroupDTO        `json:"groups"`
	Rules                 []RuleDTO         `json:"rules"`
	Providers             []ProviderDTO     `json:"providers"`
	BaseYAML              string            `json:"base_yaml"`
	ProfileTitle          string            `json:"profile_title"`
	Filename              string            `json:"filename"`
	ProfileUpdateInterval int               `json:"profile_update_interval"`
	ProxiesInterval       int               `json:"proxies_interval"`
}

func (t *Tools) GetMihomoConfig(ctx context.Context, _ *mcp.CallToolRequest, in GetConfigInput) (*mcp.CallToolResult, GetConfigOutput, error) {
	view, err := t.svc.Get(ctx, in.UserID, in.FallbackToBase)
	if err != nil {
		return nil, GetConfigOutput{}, mapMihomoError(err, 0)
	}

	aliases := make([]InboundAliasDTO, 0, len(view.Draft.InboundAliases))
	for _, id := range slices.Sorted(maps.Keys(view.Draft.InboundAliases)) {
		aliases = append(aliases, InboundAliasDTO{InboundID: id, Name: view.Draft.InboundAliases[id]})
	}

	return nil, GetConfigOutput{
		Scope:                 view.Scope,
		ConfigID:              view.ConfigID,
		UserID:                view.UserID,
		Revision:              view.Revision,
		AssignedInboundIDs:    view.AssignedInboundIDs,
		HideGlobal:            view.Draft.Profile.HideGlobal,
		BlockUnsupportedUDP:   view.Draft.Profile.BlockUnsupportedUDP,
		InboundAliases:        aliases,
		Groups:                groupsToDTO(view.Draft.Groups),
		Rules:                 rulesToDTO(view.Draft.Rules),
		Providers:             providersToDTO(view.Draft.Providers),
		BaseYAML:              view.Draft.BaseYAML,
		ProfileTitle:          view.Draft.Profile.Title,
		Filename:              view.Draft.Profile.Filename,
		ProfileUpdateInterval: view.Draft.Profile.UpdateInterval,
		ProxiesInterval:       view.Draft.Profile.ProxiesInterval,
	}, nil
}

// ---- validate_mihomo_config -------------------------------------------------

type ValidateConfigInput struct {
	UserID                *int64            `json:"user_id,omitempty" jsonschema:"Omit to validate against all fleet inbounds (base config); set to scope UDP-leak warnings and generated-YAML infos to this user's assigned inbounds."`
	HideGlobal            bool              `json:"hide_global,omitempty" jsonschema:"Hide Mihomo's built-in GLOBAL group in clients (sets global-client-fingerprint/hide behavior)."`
	BlockUnsupportedUDP   bool              `json:"block_unsupported_udp,omitempty" jsonschema:"Auto-insert UDP reject rules for rules targeting groups/inbounds that may select udp=false proxies (skipped on rules whose target group can resolve to PASS)."`
	InboundAliases        []InboundAliasDTO `json:"inbound_aliases,omitempty" jsonschema:"Config-wide display name overrides keyed by inbound_id."`
	Groups                []GroupDTO        `json:"groups" jsonschema:"Ordered proxy-groups array (referenced by 0-based group_idx)."`
	Rules                 []RuleDTO         `json:"rules" jsonschema:"Ordered routing rules array (top-level MATCH is allowed at any position; add a trailing catch-all MATCH if desired)."`
	Providers             []ProviderDTO     `json:"providers" jsonschema:"Ordered rule-providers array (referenced by 0-based provider_idx)."`
	BaseYAML              string            `json:"base_yaml" jsonschema:"Base Mihomo YAML snippet (max 256 KiB; must not contain generated keys like proxies, proxy-groups, rules, rule-providers)."`
	ProfileTitle          string            `json:"profile_title" jsonschema:"Subscription profile display title (supports {user} placeholder)."`
	Filename              string            `json:"filename" jsonschema:"Content-Disposition download filename (supports {user} placeholder)."`
	ProfileUpdateInterval int               `json:"profile_update_interval" jsonschema:"Recommended client subscription refresh interval in hours (>= 1)."`
	ProxiesInterval       *int              `json:"proxies_interval,omitempty" jsonschema:"Core-level refresh interval in seconds for generated proxy-providers (>= 1; defaults to 3600 when omitted)."`
}

type ValidationErrorDTO struct {
	Section       string   `json:"section,omitempty"`
	Code          string   `json:"code"`
	Title         string   `json:"title"`
	Message       string   `json:"message"`
	GroupIdx      *int     `json:"group_idx,omitempty"`
	MemberIndices []int    `json:"member_indices,omitempty"`
	RuleIdx       *int     `json:"rule_idx,omitempty"`
	ProviderIdx   *int     `json:"provider_idx,omitempty"`
	RuleType      string   `json:"rule_type,omitempty"`
	TargetName    string   `json:"target_name,omitempty"`
	ConflictName  string   `json:"conflict_name,omitempty"`
	Inbounds      []string `json:"inbounds,omitempty"`
	FallsToDirect bool     `json:"falls_to_direct,omitempty"`
}

type ValidateConfigOutput struct {
	Valid    bool                 `json:"valid"`
	Errors   []ValidationErrorDTO `json:"errors"`
	Warnings []ValidationErrorDTO `json:"warnings"`
	Infos    []ValidationErrorDTO `json:"infos"`
}

func (t *Tools) ValidateMihomoConfig(ctx context.Context, _ *mcp.CallToolRequest, in ValidateConfigInput) (*mcp.CallToolResult, ValidateConfigOutput, error) {
	draft, err := payloadToDraft(
		in.HideGlobal, in.BlockUnsupportedUDP, in.InboundAliases,
		in.Groups, in.Rules, in.Providers,
		in.BaseYAML, in.ProfileTitle, in.Filename, in.ProfileUpdateInterval, in.ProxiesInterval,
	)
	if err != nil {
		return nil, ValidateConfigOutput{
			Valid: false,
			Errors: []ValidationErrorDTO{{
				Code:    mihomo.CodeValidationError,
				Title:   mihomo.DiagnosticTitle(mihomo.CodeValidationError),
				Message: err.Error(),
			}},
			Warnings: []ValidationErrorDTO{},
			Infos:    []ValidationErrorDTO{},
		}, nil
	}

	res, err := t.svc.Validate(ctx, in.UserID, draft)
	if err != nil {
		return nil, ValidateConfigOutput{}, mapMihomoError(err, 0)
	}

	errs := diagnosticsToDTO(res.Errors)
	warnings := diagnosticsToDTO(res.Warnings)
	infos := diagnosticsToDTO(res.Infos)

	return nil, ValidateConfigOutput{
		Valid:    len(errs) == 0,
		Errors:   errs,
		Warnings: warnings,
		Infos:    infos,
	}, nil
}

func diagnosticsToDTO(in []mihomo.Diagnostic) []ValidationErrorDTO {
	out := make([]ValidationErrorDTO, 0, len(in))
	for _, d := range in {
		out = append(out, ValidationErrorDTO{
			Section:       string(d.Section),
			Code:          d.Code,
			Title:         d.Title,
			Message:       d.Message,
			GroupIdx:      d.GroupIdx,
			MemberIndices: d.MemberIndices,
			RuleIdx:       d.RuleIdx,
			ProviderIdx:   d.ProviderIdx,
			RuleType:      d.RuleType,
			TargetName:    d.TargetName,
			ConflictName:  d.ConflictName,
			Inbounds:      d.Inbounds,
			FallsToDirect: d.FallsToDirect,
		})
	}

	return out
}

// ---- save_mihomo_config -----------------------------------------------------

type SaveConfigInput struct {
	UserID                *int64            `json:"user_id,omitempty" jsonschema:"Omit to save the shared base config; set to save an existing personal custom config for this user."`
	ExpectedRevision      *int64            `json:"expected_revision,omitempty" jsonschema:"Optimistic-locking revision from get_mihomo_config; fails with conflict if the stored revision changed."`
	HideGlobal            bool              `json:"hide_global,omitempty" jsonschema:"Hide Mihomo's built-in GLOBAL group in clients."`
	BlockUnsupportedUDP   bool              `json:"block_unsupported_udp,omitempty" jsonschema:"Auto-insert UDP reject rules for rules targeting groups/inbounds that may select udp=false proxies (skipped on rules whose target group can resolve to PASS)."`
	InboundAliases        []InboundAliasDTO `json:"inbound_aliases,omitempty" jsonschema:"Config-wide display name overrides keyed by inbound_id."`
	Groups                []GroupDTO        `json:"groups" jsonschema:"Complete ordered proxy-groups array (referenced by 0-based group_idx)."`
	Rules                 []RuleDTO         `json:"rules" jsonschema:"Complete ordered routing rules array (top-level MATCH is allowed at any position; add a trailing catch-all MATCH if desired)."`
	Providers             []ProviderDTO     `json:"providers" jsonschema:"Complete ordered rule-providers array (referenced by 0-based provider_idx)."`
	BaseYAML              string            `json:"base_yaml" jsonschema:"Base Mihomo YAML snippet (max 256 KiB; must not contain generated keys)."`
	ProfileTitle          string            `json:"profile_title" jsonschema:"Subscription profile display title (supports {user} placeholder)."`
	Filename              string            `json:"filename" jsonschema:"Download filename (supports {user} placeholder)."`
	ProfileUpdateInterval int               `json:"profile_update_interval" jsonschema:"Client subscription refresh interval in hours (>= 1)."`
	ProxiesInterval       *int              `json:"proxies_interval,omitempty" jsonschema:"Core-level refresh interval in seconds for generated proxy-providers (>= 1; defaults to 3600 when omitted)."`
}

type SaveConfigOutput struct {
	Saved    bool   `json:"saved"`
	Scope    string `json:"scope"`
	ConfigID int64  `json:"config_id"`
	UserID   *int64 `json:"user_id,omitempty"`
	Revision int64  `json:"revision"`
	Changed  bool   `json:"changed"`
}

func (t *Tools) SaveMihomoConfig(ctx context.Context, _ *mcp.CallToolRequest, in SaveConfigInput) (*mcp.CallToolResult, SaveConfigOutput, error) {
	draft, err := payloadToDraft(
		in.HideGlobal, in.BlockUnsupportedUDP, in.InboundAliases,
		in.Groups, in.Rules, in.Providers,
		in.BaseYAML, in.ProfileTitle, in.Filename, in.ProfileUpdateInterval, in.ProxiesInterval,
	)
	if err != nil {
		return nil, SaveConfigOutput{}, mcpserver.ValidationError(err.Error(), nil)
	}

	res, err := t.svc.Save(ctx, in.UserID, in.ExpectedRevision, draft)
	if err != nil {
		return nil, SaveConfigOutput{}, mapMihomoError(err, res.CurrentRevision)
	}

	return nil, SaveConfigOutput{
		Saved:    true,
		Scope:    res.Scope,
		ConfigID: res.ConfigID,
		UserID:   res.UserID,
		Revision: res.Revision,
		Changed:  res.Changed,
	}, nil
}

// ---- patch_mihomo_config ----------------------------------------------------

type PatchConfigInput struct {
	UserID                *int64             `json:"user_id,omitempty" jsonschema:"Omit to patch the shared base config; set to patch an existing personal custom config for this user."`
	ExpectedRevision      *int64             `json:"expected_revision,omitempty" jsonschema:"Optimistic-locking revision from get_mihomo_config; fails with conflict if the stored revision changed."`
	HideGlobal            *bool              `json:"hide_global,omitempty" jsonschema:"Update hide_global flag (omit to preserve current value)."`
	BlockUnsupportedUDP   *bool              `json:"block_unsupported_udp,omitempty" jsonschema:"Update block_unsupported_udp flag (omit to preserve current value)."`
	InboundAliases        *[]InboundAliasDTO `json:"inbound_aliases,omitempty" jsonschema:"Replaces the entire inbound_aliases array when provided (pass [] to clear; omit to preserve)."`
	Groups                *[]GroupDTO        `json:"groups,omitempty" jsonschema:"Replaces the ENTIRE groups array when provided (no element-level merge; omit to preserve). Fetch current config first."`
	Rules                 *[]RuleDTO         `json:"rules,omitempty" jsonschema:"Replaces the ENTIRE rules array when provided (no element-level merge; omit to preserve). Always include existing rules such as trailing MATCH."`
	Providers             *[]ProviderDTO     `json:"providers,omitempty" jsonschema:"Replaces the ENTIRE providers array when provided (no element-level merge; omit to preserve)."`
	BaseYAML              *string            `json:"base_yaml,omitempty" jsonschema:"Replace base_yaml (max 256 KiB; omit to preserve)."`
	ProfileTitle          *string            `json:"profile_title,omitempty" jsonschema:"Replace profile_title (omit to preserve)."`
	Filename              *string            `json:"filename,omitempty" jsonschema:"Replace download filename (omit to preserve)."`
	ProfileUpdateInterval *int               `json:"profile_update_interval,omitempty" jsonschema:"Replace client subscription refresh interval in hours (>= 1; omit to preserve)."`
	ProxiesInterval       *int               `json:"proxies_interval,omitempty" jsonschema:"Replace core-level refresh interval in seconds for generated proxy-providers (>= 1; omit to preserve)."`
}

func (t *Tools) PatchMihomoConfig(ctx context.Context, _ *mcp.CallToolRequest, in PatchConfigInput) (*mcp.CallToolResult, SaveConfigOutput, error) {
	patch := mihomocfg.PatchInput{
		HideGlobal:            in.HideGlobal,
		BlockUnsupportedUDP:   in.BlockUnsupportedUDP,
		BaseYAML:              in.BaseYAML,
		ProfileTitle:          in.ProfileTitle,
		Filename:              in.Filename,
		ProfileUpdateInterval: in.ProfileUpdateInterval,
		ProxiesInterval:       in.ProxiesInterval,
	}

	if in.InboundAliases != nil {
		aliases, err := aliasesFromDTO(*in.InboundAliases)
		if err != nil {
			return nil, SaveConfigOutput{}, mcpserver.ValidationError(err.Error(), nil)
		}

		patch.InboundAliases = aliases
	}

	if in.Groups != nil {
		g := groupsFromDTO(*in.Groups)
		patch.Groups = &g
	}

	if in.Rules != nil {
		r, err := rulesFromDTO(*in.Rules, 0)
		if err != nil {
			return nil, SaveConfigOutput{}, mcpserver.ValidationError(err.Error(), nil)
		}

		patch.Rules = &r
	}

	if in.Providers != nil {
		p, err := providersFromDTO(*in.Providers)
		if err != nil {
			return nil, SaveConfigOutput{}, mcpserver.ValidationError(err.Error(), nil)
		}

		patch.Providers = &p
	}

	res, err := t.svc.Patch(ctx, in.UserID, in.ExpectedRevision, patch)
	if err != nil {
		return nil, SaveConfigOutput{}, mapMihomoError(err, res.CurrentRevision)
	}

	return nil, SaveConfigOutput{
		Saved:    true,
		Scope:    res.Scope,
		ConfigID: res.ConfigID,
		UserID:   res.UserID,
		Revision: res.Revision,
		Changed:  res.Changed,
	}, nil
}

// ---- create_mihomo_custom_config --------------------------------------------

type CreateCustomInput struct {
	UserID int64 `json:"user_id" jsonschema:"Numeric user ID for whom to create a personal custom Mihomo config cloned from the base config."`
}

type CreateCustomOutput struct {
	Created  bool  `json:"created"`
	UserID   int64 `json:"user_id"`
	ConfigID int64 `json:"config_id"`
	Revision int64 `json:"revision"`
}

func (t *Tools) CreateMihomoCustomConfig(ctx context.Context, _ *mcp.CallToolRequest, in CreateCustomInput) (*mcp.CallToolResult, CreateCustomOutput, error) {
	id, rev, err := t.svc.CreateCustom(ctx, in.UserID)
	if err != nil {
		return nil, CreateCustomOutput{}, mapMihomoError(err, 0)
	}

	return nil, CreateCustomOutput{
		Created:  true,
		UserID:   in.UserID,
		ConfigID: id,
		Revision: rev,
	}, nil
}

// ---- delete_mihomo_custom_config --------------------------------------------

type DeleteCustomInput struct {
	UserID int64 `json:"user_id" jsonschema:"Numeric user ID whose personal custom Mihomo config should be deleted."`
}

type DeleteCustomOutput struct {
	Deleted bool  `json:"deleted"`
	UserID  int64 `json:"user_id"`
}

func (t *Tools) DeleteMihomoCustomConfig(ctx context.Context, _ *mcp.CallToolRequest, in DeleteCustomInput) (*mcp.CallToolResult, DeleteCustomOutput, error) {
	if err := t.svc.DeleteCustom(ctx, in.UserID); err != nil {
		return nil, DeleteCustomOutput{}, mapMihomoError(err, 0)
	}

	return nil, DeleteCustomOutput{Deleted: true, UserID: in.UserID}, nil
}

// ---- converters & error mapping ---------------------------------------------

func payloadToDraft(
	hideGlobal, blockUDP bool,
	aliasesDTO []InboundAliasDTO,
	groupsDTO []GroupDTO,
	rulesDTO []RuleDTO,
	provsDTO []ProviderDTO,
	baseYAML, title, filename string,
	updateInterval int,
	proxiesInterval *int,
) (mihomo.ConfigDraft, error) {
	pInterval := mihomo.DefaultProxiesInterval
	if proxiesInterval != nil {
		pInterval = *proxiesInterval
	}

	var aliases map[int64]string

	if aliasesDTO != nil {
		var err error

		aliases, err = aliasesFromDTO(aliasesDTO)
		if err != nil {
			return mihomo.ConfigDraft{}, err
		}
	}

	rules, err := rulesFromDTO(rulesDTO, 0)
	if err != nil {
		return mihomo.ConfigDraft{}, err
	}

	provs, err := providersFromDTO(provsDTO)
	if err != nil {
		return mihomo.ConfigDraft{}, err
	}

	return mihomo.ConfigDraft{
		InboundAliases: aliases,
		Groups:         groupsFromDTO(groupsDTO),
		Rules:          rules,
		Providers:      provs,
		BaseYAML:       baseYAML,
		Profile: mihomo.Profile{
			Title:               strings.TrimSpace(title),
			Filename:            strings.TrimSpace(filename),
			UpdateInterval:      updateInterval,
			ProxiesInterval:     pInterval,
			HideGlobal:          hideGlobal,
			BlockUnsupportedUDP: blockUDP,
		},
	}, nil
}

func aliasesFromDTO(in []InboundAliasDTO) (map[int64]string, error) {
	out := make(map[int64]string, len(in))
	for _, a := range in {
		if a.InboundID <= 0 {
			return nil, mihomo.ErrInboundAliasRef
		}

		if _, dup := out[a.InboundID]; dup {
			return nil, mihomo.ErrInboundAliasRef
		}

		out[a.InboundID] = strings.TrimSpace(a.Name)
	}

	return out, nil
}

func groupsFromDTO(in []GroupDTO) []mihomo.GroupDraft {
	out := make([]mihomo.GroupDraft, 0, len(in))
	for _, g := range in {
		members := make([]mihomo.RefDraft, 0, len(g.Members))
		for _, m := range g.Members {
			members = append(members, mihomo.RefDraft{
				Kind:      mihomo.PolicyKind(strings.TrimSpace(m.Kind)),
				InboundID: m.InboundID,
				GroupIdx:  m.GroupIdx,
				Alias:     strings.TrimSpace(m.Alias),
				Default:   m.Default,
			})
		}

		out = append(out, mihomo.GroupDraft{
			Name:      strings.TrimSpace(g.Name),
			Type:      mihomo.ProxyGroupType(strings.TrimSpace(g.Type)),
			URL:       strings.TrimSpace(g.URL),
			Interval:  g.Interval,
			Tolerance: g.Tolerance,
			Lazy:      g.Lazy,
			Hidden:    g.Hidden,
			Members:   members,
		})
	}

	return out
}

func groupsToDTO(in []mihomo.GroupDraft) []GroupDTO {
	out := make([]GroupDTO, 0, len(in))
	for _, g := range in {
		members := make([]GroupMemberDTO, 0, len(g.Members))
		for _, m := range g.Members {
			members = append(members, GroupMemberDTO{
				Kind:      string(m.Kind),
				InboundID: m.InboundID,
				GroupIdx:  m.GroupIdx,
				Alias:     m.Alias,
				Default:   m.Default,
			})
		}

		out = append(out, GroupDTO{
			Name:      g.Name,
			Type:      g.Type.String(),
			URL:       g.URL,
			Interval:  g.Interval,
			Tolerance: g.Tolerance,
			Lazy:      g.Lazy,
			Hidden:    g.Hidden,
			Members:   members,
		})
	}

	return out
}

const maxDecodeRuleDepth = 16

func rulesFromDTO(in []RuleDTO, depth int) ([]mihomo.RuleDraft, error) {
	if depth > maxDecodeRuleDepth {
		return nil, mihomo.ErrRuleDepthExceeded
	}

	out := make([]mihomo.RuleDraft, 0, len(in))
	for _, r := range in {
		rd := mihomo.RuleDraft{
			Type:        mihomo.RuleType(strings.TrimSpace(r.Type)),
			Value:       r.Value,
			ProviderIdx: r.ProviderIdx,
			NoResolve:   r.NoResolve,
		}

		if r.Target != nil {
			rd.Target = &mihomo.RefDraft{
				Kind:      mihomo.PolicyKind(strings.TrimSpace(r.Target.Kind)),
				InboundID: r.Target.InboundID,
				GroupIdx:  r.Target.GroupIdx,
			}
		}

		if len(r.Children) > 0 {
			childDTOs := make([]RuleDTO, 0, len(r.Children))
			for _, rawChild := range r.Children {
				b, err := json.Marshal(rawChild)
				if err != nil {
					return nil, err
				}

				var child RuleDTO
				if err := json.Unmarshal(b, &child); err != nil {
					return nil, err
				}

				childDTOs = append(childDTOs, child)
			}

			children, err := rulesFromDTO(childDTOs, depth+1)
			if err != nil {
				return nil, err
			}

			rd.Children = children
		}

		out = append(out, rd)
	}

	return out, nil
}

func rulesToDTO(in []mihomo.RuleDraft) []RuleDTO {
	out := make([]RuleDTO, 0, len(in))
	for _, r := range in {
		rd := RuleDTO{
			Type:        r.Type.String(),
			Value:       r.Value,
			ProviderIdx: r.ProviderIdx,
			NoResolve:   r.NoResolve,
		}

		if r.Target != nil {
			rd.Target = &PolicyRefDTO{
				Kind:      string(r.Target.Kind),
				InboundID: r.Target.InboundID,
				GroupIdx:  r.Target.GroupIdx,
			}
		}

		if len(r.Children) > 0 {
			rd.Children = make([]map[string]any, 0, len(r.Children))
			for _, c := range r.Children {
				rd.Children = append(rd.Children, ruleDraftToMap(c))
			}
		}

		out = append(out, rd)
	}

	return out
}

func ruleDraftToMap(r mihomo.RuleDraft) map[string]any {
	m := map[string]any{
		"type": r.Type.String(),
	}

	if r.Value != nil {
		m["value"] = *r.Value
	}

	if r.ProviderIdx != nil {
		m["provider_idx"] = *r.ProviderIdx
	}

	if r.NoResolve != nil {
		m["no_resolve"] = *r.NoResolve
	}

	if len(r.Children) > 0 {
		children := make([]map[string]any, 0, len(r.Children))
		for _, c := range r.Children {
			children = append(children, ruleDraftToMap(c))
		}

		m["children"] = children
	}

	return m
}

func providersFromDTO(in []ProviderDTO) ([]mihomo.RuleProvider, error) {
	out := make([]mihomo.RuleProvider, 0, len(in))
	for _, p := range in {
		src := mihomo.RuleProviderSource(strings.TrimSpace(p.Source))
		if src == "" {
			src = mihomo.RuleProviderExternal
		}

		rp := mihomo.RuleProvider{
			Name:           strings.TrimSpace(p.Name),
			Source:         src,
			Behavior:       strings.TrimSpace(p.Behavior),
			Format:         strings.TrimSpace(p.Format),
			URL:            strings.TrimSpace(p.URL),
			Interval:       p.Interval,
			Mirror:         p.Mirror,
			MirrorInterval: p.MirrorInterval,
			ProxyIDs:       p.ProxyIDs,
		}

		if src == mihomo.RuleProviderAuthored {
			rp.Behavior = "classical"
			rp.Format = "text"
			rp.Mirror = false
			rp.MirrorInterval = 0
			rp.ProxyIDs = nil

			matchers, err := matchersFromRaw(p.Matchers, 0)
			if err != nil {
				return nil, err
			}

			rp.Matchers = matchers
		} else if !rp.Mirror {
			rp.ProxyIDs = nil
		}

		out = append(out, rp)
	}

	return out, nil
}

func matchersFromRaw(in []map[string]any, depth int) ([]mihomo.RoutingRule, error) {
	if len(in) == 0 {
		return nil, nil
	}

	if depth > maxDecodeRuleDepth {
		return nil, mihomo.ErrRuleDepthExceeded
	}

	out := make([]mihomo.RoutingRule, 0, len(in))
	for _, raw := range in {
		b, err := json.Marshal(raw)
		if err != nil {
			return nil, err
		}

		var dto RuleDTO
		if err := json.Unmarshal(b, &dto); err != nil {
			return nil, err
		}

		var target *mihomo.PolicyRef
		if dto.Target != nil {
			target = &mihomo.PolicyRef{Kind: mihomo.PolicyKind(strings.TrimSpace(dto.Target.Kind))}
		}

		var providerID *int64

		if dto.ProviderIdx != nil {
			id := int64(*dto.ProviderIdx)
			providerID = &id
		}

		var val *string

		if dto.Value != nil {
			v := strings.TrimSpace(*dto.Value)
			val = &v
		}

		children, err := matchersFromRaw(dto.Children, depth+1)
		if err != nil {
			return nil, err
		}

		out = append(out, mihomo.RoutingRule{
			Type:       mihomo.RuleType(strings.TrimSpace(dto.Type)),
			Value:      val,
			ProviderID: providerID,
			NoResolve:  dto.NoResolve,
			Target:     target,
			Children:   children,
		})
	}

	return out, nil
}

func providersToDTO(in []mihomo.RuleProvider) []ProviderDTO {
	out := make([]ProviderDTO, 0, len(in))
	for _, p := range in {
		src := string(p.Source)
		if src == "" {
			src = string(mihomo.RuleProviderExternal)
		}

		var matchers []map[string]any
		if len(p.Matchers) > 0 {
			matchers = make([]map[string]any, 0, len(p.Matchers))
			for _, m := range p.Matchers {
				matchers = append(matchers, routingRuleToMap(m))
			}
		}

		var proxyIDs []int64
		if len(p.ProxyIDs) > 0 {
			proxyIDs = make([]int64, len(p.ProxyIDs))
			copy(proxyIDs, p.ProxyIDs)
		}

		out = append(out, ProviderDTO{
			Name:           p.Name,
			Source:         src,
			Behavior:       p.Behavior,
			Format:         p.Format,
			URL:            p.URL,
			Interval:       p.Interval,
			Mirror:         p.Mirror,
			MirrorInterval: p.MirrorInterval,
			ProxyIDs:       proxyIDs,
			Matchers:       matchers,
		})
	}

	return out
}

func routingRuleToMap(r mihomo.RoutingRule) map[string]any {
	m := map[string]any{
		"type": r.Type.String(),
	}

	if r.Value != nil {
		m["value"] = *r.Value
	}

	if r.NoResolve != nil {
		m["no_resolve"] = *r.NoResolve
	}

	if len(r.Children) > 0 {
		children := make([]map[string]any, 0, len(r.Children))
		for _, c := range r.Children {
			children = append(children, routingRuleToMap(c))
		}

		m["children"] = children
	}

	return m
}

func mapMihomoError(err error, currentRev int64) error {
	switch {
	case errors.Is(err, entity.ErrRevisionMismatch):
		return mcpserver.RevisionMismatchError("config revision has changed; call subgen_get_mihomo_config to reload the latest revision and retry", map[string]any{
			"current_revision": currentRev,
		})
	case errors.Is(err, entity.ErrUserNotFound), errors.Is(err, sql.ErrNoRows):
		return mcpserver.NotFoundError("user not found; call subgen_list_users to discover valid user IDs")
	case errors.Is(err, entity.ErrUserConfigNotFound):
		return mcpserver.NotFoundError("user has no custom mihomo config; pass fallback_to_base=true to read the base config or call subgen_create_mihomo_custom_config first")
	case errors.Is(err, entity.ErrUserConfigExists):
		return mcpserver.ConflictError("user already has a custom mihomo config; call subgen_get_mihomo_config with user_id to inspect it")
	case errors.Is(err, entity.ErrRuleProviderNameTaken):
		return mcpserver.ConflictError("rule-provider name already exists in this config")
	case errors.Is(err, entity.ErrProxyNotFound):
		return mcpserver.NotFoundError("one or more proxy_ids do not exist; call subgen_list_proxies to discover valid proxy IDs")
	default:
		if iss, ok := mihomocfg.ClassifyValidationErr(err); ok {
			var details map[string]any
			if iss.ConflictName != "" {
				details = map[string]any{"conflict_name": iss.ConflictName}
			}

			return mcpserver.ValidationError(iss.Message, details)
		}

		return err
	}
}
