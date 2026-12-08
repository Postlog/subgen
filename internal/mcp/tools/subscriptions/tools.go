// Package subscriptions registers the 8 subscription client, device name, render, and
// fleet snapshot MCP tools.
package subscriptions

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/postlog/subgen/internal/entity"
	mcpserver "github.com/postlog/subgen/internal/mcp/server"
	"github.com/postlog/subgen/internal/mihomo"
	"github.com/postlog/subgen/internal/mihomo/render"
	"github.com/postlog/subgen/internal/token"
	"github.com/postlog/subgen/internal/useragent"
	"github.com/postlog/subgen/internal/utils"
)

// Tools groups all subscription-related MCP handlers.
type Tools struct {
	users      usersRepo
	ops        usersUseCase
	fleet      fleetService
	routing    routingRepo
	status     substatusService
	secret     string
	publicBase string
}

// New constructs the subscriptions MCP toolset.
func New(users usersRepo, ops usersUseCase, fleet fleetService, routing routingRepo, status substatusService, secret, publicBase string) *Tools {
	return &Tools{
		users:      users,
		ops:        ops,
		fleet:      fleet,
		routing:    routing,
		status:     status,
		secret:     secret,
		publicBase: publicBase,
	}
}

// Register adds all 8 subscription/fleet tools to the MCP server.
func (t *Tools) Register(s *mcp.Server) {
	kindEnum := mcpserver.SetEnum([]string{"kind"}, string(entity.ConfigKindMihomo))

	mcpserver.AddScopedTool(
		s,
		&mcp.Tool{
			Name:        "subgen_list_user_subscription_clients",
			Description: "List observed subscription fetch clients (devices/User-Agents) and revision sync status for a user.",
			InputSchema: mcpserver.InputSchemaFor[ListSubscriptionClientsInput](kindEnum),
			Annotations: &mcp.ToolAnnotations{
				Title:           "List user subscription clients",
				ReadOnlyHint:    true,
				DestructiveHint: utils.Ptr(false),
				IdempotentHint:  true,
				OpenWorldHint:   utils.Ptr(false),
			},
		},
		entity.MCPScopeRead,
		t.ListUserSubscriptionClients,
	)

	mcpserver.AddScopedTool(
		s,
		&mcp.Tool{
			Name:        "subgen_delete_user_subscription_client",
			Description: "Delete one observed subscription client record for a user.",
			InputSchema: mcpserver.InputSchemaFor[DeleteSubscriptionClientInput](kindEnum),
			Annotations: &mcp.ToolAnnotations{
				Title:           "Delete subscription client record",
				IdempotentHint:  true,
				DestructiveHint: utils.Ptr(true),
				OpenWorldHint:   utils.Ptr(false),
			},
		},
		entity.MCPScopeWrite,
		t.DeleteUserSubscriptionClient,
	)

	mcpserver.AddScopedTool(
		s,
		&mcp.Tool{
			Name:        "subgen_clear_user_subscription_clients",
			Description: "Clear all observed subscription client history for a user.",
			InputSchema: mcpserver.InputSchemaFor[ClearSubscriptionClientsInput](kindEnum),
			Annotations: &mcp.ToolAnnotations{
				Title:           "Clear subscription client history",
				IdempotentHint:  true,
				DestructiveHint: utils.Ptr(true),
				OpenWorldHint:   utils.Ptr(false),
			},
		},
		entity.MCPScopeWrite,
		t.ClearUserSubscriptionClients,
	)

	mcpserver.AddScopedTool(
		s,
		&mcp.Tool{
			Name:        "subgen_list_user_device_names",
			Description: "List custom HWID-to-label device names for a user (paginated).",
			InputSchema: mcpserver.InputSchemaFor[ListDeviceNamesInput](
				mcpserver.SetMin([]string{"page"}, 1),
			),
			Annotations: &mcp.ToolAnnotations{
				Title:           "List user device names",
				ReadOnlyHint:    true,
				DestructiveHint: utils.Ptr(false),
				IdempotentHint:  true,
				OpenWorldHint:   utils.Ptr(false),
			},
		},
		entity.MCPScopeRead,
		t.ListUserDeviceNames,
	)

	mcpserver.AddScopedTool(
		s,
		&mcp.Tool{
			Name:        "subgen_save_user_device_name",
			Description: "Save or update a human-readable device name for a user's observed HWID.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Save user device name",
				DestructiveHint: utils.Ptr(false),
				IdempotentHint:  true,
				OpenWorldHint:   utils.Ptr(false),
			},
		},
		entity.MCPScopeWrite,
		t.SaveUserDeviceName,
	)

	mcpserver.AddScopedTool(
		s,
		&mcp.Tool{
			Name:        "subgen_delete_user_device_name",
			Description: "Delete a custom device name mapping for a user's HWID.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Delete user device name",
				IdempotentHint:  true,
				DestructiveHint: utils.Ptr(true),
				OpenWorldHint:   utils.Ptr(false),
			},
		},
		entity.MCPScopeWrite,
		t.DeleteUserDeviceName,
	)

	mcpserver.AddScopedTool(
		s,
		&mcp.Tool{
			Name:        "subgen_render_user_subscription",
			Description: "Render a user's main Mihomo YAML subscription config and profile metadata without recording a client fetch. Use subgen_render_user_proxy_provider and subgen_render_user_rule_provider to inspect individual live provider payloads referenced by this YAML.",
			InputSchema: mcpserver.InputSchemaFor[RenderSubscriptionInput](kindEnum),
			Annotations: &mcp.ToolAnnotations{
				Title:           "Render user subscription YAML",
				ReadOnlyHint:    true,
				DestructiveHint: utils.Ptr(false),
				IdempotentHint:  true,
				OpenWorldHint:   utils.Ptr(false),
			},
		},
		entity.MCPScopeRead,
		t.RenderUserSubscription,
	)

	mcpserver.AddScopedTool(
		s,
		&mcp.Tool{
			Name:        "subgen_render_user_proxy_provider",
			Description: "Render a live Mihomo proxy-provider YAML payload (proxies: [...]) for a user without recording a client fetch. Supports scope=all (/proxies), scope=group (/proxies/groups/{name}), and scope=inbound (/proxies/inbounds/{id}).",
			InputSchema: mcpserver.InputSchemaFor[RenderProxyProviderInput](
				kindEnum,
				mcpserver.SetEnum([]string{"scope"}, proxyProviderScopeAll, proxyProviderScopeGroup, proxyProviderScopeInbound),
			),
			Annotations: &mcp.ToolAnnotations{
				Title:           "Render user proxy-provider YAML",
				ReadOnlyHint:    true,
				DestructiveHint: utils.Ptr(false),
				IdempotentHint:  true,
				OpenWorldHint:   utils.Ptr(false),
			},
		},
		entity.MCPScopeRead,
		t.RenderUserProxyProvider,
	)

	mcpserver.AddScopedTool(
		s,
		&mcp.Tool{
			Name:        "subgen_render_user_rule_provider",
			Description: "Render a live authored classical rule-provider text payload (/rules/{name}) from a user's effective config without querying panels or recording a client fetch.",
			InputSchema: mcpserver.InputSchemaFor[RenderRuleProviderInput](kindEnum),
			Annotations: &mcp.ToolAnnotations{
				Title:           "Render user authored rule-provider",
				ReadOnlyHint:    true,
				DestructiveHint: utils.Ptr(false),
				IdempotentHint:  true,
				OpenWorldHint:   utils.Ptr(false),
			},
		},
		entity.MCPScopeRead,
		t.RenderUserRuleProvider,
	)

	mcpserver.AddScopedTool(
		s,
		&mcp.Tool{
			Name:        "subgen_get_fleet_snapshot",
			Description: "Fetch a single-call overview of all fleet subscribers, unreachable nodes, traffic counters, and optionally resolved proxies. Prefer this over multiple subgen_list_users + subgen_get_users_live calls for a fleet-wide health check.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Get fleet snapshot",
				ReadOnlyHint:    true,
				DestructiveHint: utils.Ptr(false),
				IdempotentHint:  true,
				OpenWorldHint:   utils.Ptr(true),
			},
		},
		entity.MCPScopeRead,
		t.GetFleetSnapshot,
	)
}

func resolveKind(raw string) (entity.ConfigKind, error) {
	k := strings.TrimSpace(raw)
	if k == "" {
		return entity.ConfigKindMihomo, nil
	}

	if entity.ConfigKind(k) != entity.ConfigKindMihomo {
		return "", mcpserver.ValidationError("unsupported subscription kind; supported: mihomo", nil)
	}

	return entity.ConfigKindMihomo, nil
}

// ---- list_user_subscription_clients -----------------------------------------

type ListSubscriptionClientsInput struct {
	UserID int64  `json:"user_id" jsonschema:"Numeric user ID from subgen_list_users."`
	Kind   string `json:"kind,omitempty" jsonschema:"Subscription format kind: mihomo (default)."`
}

type SubscriptionClientOut struct {
	UserAgent      string `json:"user_agent"`
	Label          string `json:"label"`
	Platform       string `json:"platform"`
	HWID           string `json:"hwid"`
	DeviceName     string `json:"device_name,omitempty"`
	Revision       int64  `json:"revision"`
	Personal       bool   `json:"personal"`
	Current        bool   `json:"current"`
	ContentChanged bool   `json:"content_changed,omitempty"`
	FetchedAt      int64  `json:"fetched_at"`
}

type ListSubscriptionClientsOutput struct {
	UserID         int64                   `json:"user_id"`
	Kind           string                  `json:"kind"`
	TargetRevision int64                   `json:"target_revision"`
	TargetPersonal bool                    `json:"target_personal"`
	Clients        []SubscriptionClientOut `json:"clients"`
}

func (t *Tools) ListUserSubscriptionClients(ctx context.Context, _ *mcp.CallToolRequest, in ListSubscriptionClientsInput) (*mcp.CallToolResult, ListSubscriptionClientsOutput, error) {
	kind, err := resolveKind(in.Kind)
	if err != nil {
		return nil, ListSubscriptionClientsOutput{}, err
	}

	target, clients, err := t.status.UserClients(ctx, in.UserID)
	if err != nil {
		if errors.Is(err, entity.ErrUserNotFound) || errors.Is(err, sql.ErrNoRows) {
			return nil, ListSubscriptionClientsOutput{}, mcpserver.NotFoundError("user not found; call subgen_list_users to discover valid user IDs")
		}

		return nil, ListSubscriptionClientsOutput{}, fmt.Errorf("substatus.UserClients: %w", err)
	}

	items := make([]SubscriptionClientOut, 0, len(clients))
	for _, c := range clients {
		cleanUA := useragent.SanitizeHeader(c.UserAgent, useragent.MaxUserAgentBytes)
		cleanHWID := useragent.SanitizeHeader(c.HWID, useragent.MaxHWIDBytes)
		label, platform := useragent.Label(cleanUA)

		items = append(items, SubscriptionClientOut{
			UserAgent:      cleanUA,
			Label:          label,
			Platform:       platform,
			HWID:           cleanHWID,
			DeviceName:     c.DeviceName,
			Revision:       c.Version.Revision,
			Personal:       c.Version.Personal,
			Current:        c.Current,
			ContentChanged: c.ContentChanged,
			FetchedAt:      c.FetchedAt,
		})
	}

	return nil, ListSubscriptionClientsOutput{
		UserID:         in.UserID,
		Kind:           string(kind),
		TargetRevision: target.Revision,
		TargetPersonal: target.Personal,
		Clients:        items,
	}, nil
}

// ---- delete_user_subscription_client ----------------------------------------

type DeleteSubscriptionClientInput struct {
	UserID    int64  `json:"user_id" jsonschema:"Numeric user ID from subgen_list_users."`
	UserAgent string `json:"user_agent" jsonschema:"Exact user_agent value from subgen_list_user_subscription_clients."`
	HWID      string `json:"hwid" jsonschema:"Device hardware ID (X-HWID value from subgen_list_user_subscription_clients; empty string if none)."`
	Kind      string `json:"kind,omitempty" jsonschema:"Subscription format kind: mihomo (default)."`
}

type DeleteSubscriptionClientOutput struct {
	Deleted bool `json:"deleted"`
}

func (t *Tools) DeleteUserSubscriptionClient(ctx context.Context, _ *mcp.CallToolRequest, in DeleteSubscriptionClientInput) (*mcp.CallToolResult, DeleteSubscriptionClientOutput, error) {
	kind, err := resolveKind(in.Kind)
	if err != nil {
		return nil, DeleteSubscriptionClientOutput{}, err
	}

	if err := t.users.DeleteSubscriptionClient(ctx, in.UserID, kind, in.UserAgent, in.HWID); err != nil {
		return nil, DeleteSubscriptionClientOutput{}, fmt.Errorf("users.DeleteSubscriptionClient: %w", err)
	}

	return nil, DeleteSubscriptionClientOutput{Deleted: true}, nil
}

// ---- clear_user_subscription_clients ----------------------------------------

type ClearSubscriptionClientsInput struct {
	UserID int64  `json:"user_id" jsonschema:"Numeric user ID whose observed client history should be cleared."`
	Kind   string `json:"kind,omitempty" jsonschema:"Subscription format kind: mihomo (default)."`
}

type ClearSubscriptionClientsOutput struct {
	Cleared bool  `json:"cleared"`
	UserID  int64 `json:"user_id"`
}

func (t *Tools) ClearUserSubscriptionClients(ctx context.Context, _ *mcp.CallToolRequest, in ClearSubscriptionClientsInput) (*mcp.CallToolResult, ClearSubscriptionClientsOutput, error) {
	kind, err := resolveKind(in.Kind)
	if err != nil {
		return nil, ClearSubscriptionClientsOutput{}, err
	}

	if err := t.users.ClearSubscriptionClients(ctx, in.UserID, kind); err != nil {
		return nil, ClearSubscriptionClientsOutput{}, fmt.Errorf("users.ClearSubscriptionClients: %w", err)
	}

	return nil, ClearSubscriptionClientsOutput{Cleared: true, UserID: in.UserID}, nil
}

// ---- list_user_device_names -------------------------------------------------

type ListDeviceNamesInput struct {
	UserID int64 `json:"user_id" jsonschema:"Numeric user ID from subgen_list_users."`
	Page   int   `json:"page,omitempty" jsonschema:"1-based page number (>= 1, defaults to 1)."`
}

type DeviceNameOut struct {
	HWID string `json:"hwid"`
	Name string `json:"name"`
}

type ListDeviceNamesOutput struct {
	UserID  int64           `json:"user_id"`
	Page    int             `json:"page"`
	HasMore bool            `json:"has_more"`
	Devices []DeviceNameOut `json:"devices"`
}

func (t *Tools) ListUserDeviceNames(ctx context.Context, _ *mcp.CallToolRequest, in ListDeviceNamesInput) (*mcp.CallToolResult, ListDeviceNamesOutput, error) {
	page := max(in.Page, 1)
	if page > math.MaxInt32 {
		page = math.MaxInt32
	}

	devices, hasMore, err := t.users.ListDeviceNames(ctx, in.UserID, int32(page)) //nolint:gosec // bounded above by math.MaxInt32
	if err != nil {
		return nil, ListDeviceNamesOutput{}, fmt.Errorf("users.ListDeviceNames: %w", err)
	}

	out := make([]DeviceNameOut, 0, len(devices))
	for _, d := range devices {
		out = append(out, DeviceNameOut{
			HWID: useragent.SanitizeHeader(d.HWID, useragent.MaxHWIDBytes),
			Name: d.Name,
		})
	}

	return nil, ListDeviceNamesOutput{
		UserID:  in.UserID,
		Page:    page,
		HasMore: hasMore,
		Devices: out,
	}, nil
}

// ---- save_user_device_name --------------------------------------------------

type SaveDeviceNameInput struct {
	UserID int64  `json:"user_id" jsonschema:"Numeric user ID from subgen_list_users."`
	HWID   string `json:"hwid" jsonschema:"Observed device hardware ID (X-HWID from subgen_list_user_subscription_clients)."`
	Name   string `json:"name" jsonschema:"Human-readable device label (e.g. Alice iPhone)."`
}

type SaveDeviceNameOutput struct {
	Saved  bool   `json:"saved"`
	UserID int64  `json:"user_id"`
	HWID   string `json:"hwid"`
	Name   string `json:"name"`
}

func (t *Tools) SaveUserDeviceName(ctx context.Context, _ *mcp.CallToolRequest, in SaveDeviceNameInput) (*mcp.CallToolResult, SaveDeviceNameOutput, error) {
	hwid := strings.TrimSpace(in.HWID)
	name := strings.TrimSpace(in.Name)

	if err := t.ops.SaveDeviceName(ctx, in.UserID, entity.DeviceName{HWID: hwid, Name: name}); err != nil {
		switch {
		case errors.Is(err, entity.ErrUserNotFound), errors.Is(err, sql.ErrNoRows):
			return nil, SaveDeviceNameOutput{}, mcpserver.NotFoundError("user not found; call subgen_list_users to discover valid user IDs")
		case errors.Is(err, entity.ErrInvalidDeviceName), errors.Is(err, entity.ErrDeviceNotObserved):
			return nil, SaveDeviceNameOutput{}, mcpserver.ValidationError(err.Error(), nil)
		default:
			return nil, SaveDeviceNameOutput{}, fmt.Errorf("userOps.SaveDeviceName: %w", err)
		}
	}

	return nil, SaveDeviceNameOutput{
		Saved:  true,
		UserID: in.UserID,
		HWID:   hwid,
		Name:   name,
	}, nil
}

// ---- delete_user_device_name ------------------------------------------------

type DeleteDeviceNameInput struct {
	UserID int64  `json:"user_id" jsonschema:"Numeric user ID from subgen_list_users."`
	HWID   string `json:"hwid" jsonschema:"Device hardware ID (X-HWID) whose custom label should be deleted."`
}

type DeleteDeviceNameOutput struct {
	Deleted bool   `json:"deleted"`
	UserID  int64  `json:"user_id"`
	HWID    string `json:"hwid"`
}

func (t *Tools) DeleteUserDeviceName(ctx context.Context, _ *mcp.CallToolRequest, in DeleteDeviceNameInput) (*mcp.CallToolResult, DeleteDeviceNameOutput, error) {
	hwid := strings.TrimSpace(in.HWID)
	if hwid == "" {
		return nil, DeleteDeviceNameOutput{}, mcpserver.ValidationError("hwid is required", nil)
	}

	if err := t.users.DeleteDeviceName(ctx, in.UserID, hwid); err != nil {
		return nil, DeleteDeviceNameOutput{}, fmt.Errorf("users.DeleteDeviceName: %w", err)
	}

	return nil, DeleteDeviceNameOutput{
		Deleted: true,
		UserID:  in.UserID,
		HWID:    hwid,
	}, nil
}

// ---- render_user_subscription -----------------------------------------------

type RenderSubscriptionInput struct {
	UserID   *int64  `json:"user_id,omitempty" jsonschema:"Numeric user ID from subgen_list_users. Specify exactly one of user_id or user_name."`
	UserName *string `json:"user_name,omitempty" jsonschema:"Exact user name (case-insensitive). Specify exactly one of user_id or user_name."`
	Kind     string  `json:"kind,omitempty" jsonschema:"Subscription format kind: mihomo (default)."`
}

type RenderSubscriptionOutput struct {
	UserID                int64             `json:"user_id"`
	UserName              string            `json:"user_name"`
	Kind                  string            `json:"kind"`
	ConfigID              int64             `json:"config_id"`
	Revision              int64             `json:"revision"`
	Personal              bool              `json:"personal"`
	ProfileTitle          string            `json:"profile_title"`
	Filename              string            `json:"filename"`
	UpdateInterval        int               `json:"update_interval"`
	SubscriptionUserinfo  string            `json:"subscription_userinfo,omitempty"`
	ProxiesCount          int               `json:"proxies_count"`
	ProxyNames            []string          `json:"proxy_names"`
	YAML                  string            `json:"yaml"`
	AuthoredRuleProviders map[string]string `json:"authored_rule_providers,omitempty"`
}

func (t *Tools) resolveUser(ctx context.Context, userID *int64, userName *string) (*entity.User, error) {
	hasID := userID != nil && *userID > 0
	hasName := userName != nil && strings.TrimSpace(*userName) != ""

	if hasID == hasName {
		return nil, mcpserver.ValidationError("specify exactly one of user_id or user_name", nil)
	}

	var (
		u   *entity.User
		err error
	)

	if hasID {
		u, err = t.users.Get(ctx, *userID)
	} else {
		u, err = t.users.GetByName(ctx, strings.ToLower(strings.TrimSpace(*userName)))
	}

	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || errors.Is(err, entity.ErrUserNotFound) {
			return nil, mcpserver.NotFoundError("user not found; call subgen_list_users to discover valid user IDs and names")
		}

		return nil, fmt.Errorf("users.Get: %w", err)
	}

	return u, nil
}

func (t *Tools) RenderUserSubscription(ctx context.Context, _ *mcp.CallToolRequest, in RenderSubscriptionInput) (*mcp.CallToolResult, RenderSubscriptionOutput, error) {
	kind, err := resolveKind(in.Kind)
	if err != nil {
		return nil, RenderSubscriptionOutput{}, err
	}

	u, err := t.resolveUser(ctx, in.UserID, in.UserName)
	if err != nil {
		return nil, RenderSubscriptionOutput{}, err
	}

	sub, hasUsage, err := t.fleet.Subscriber(ctx, *u)
	if err != nil {
		return nil, RenderSubscriptionOutput{}, fmt.Errorf("fleet.Subscriber: %w", err)
	}

	stored, version, err := t.routing.SubscriptionProfile(ctx, u.ID)
	if err != nil {
		return nil, RenderSubscriptionOutput{}, fmt.Errorf("routing.SubscriptionProfile: %w", err)
	}

	profile := stored.Profile

	opts := render.OptionsFromProfile(version.ID, stored, t.publicBase)
	opts.Token = token.Make(t.secret, u.SubID)

	body, err := render.Render(sub, opts)
	if err != nil {
		return nil, RenderSubscriptionOutput{}, fmt.Errorf("render.Render: %w", err)
	}

	var authored map[string]string

	for _, rp := range stored.Providers {
		if rp.Source == mihomo.RuleProviderAuthored {
			if authored == nil {
				authored = make(map[string]string)
			}

			authored[rp.Name] = string(render.RenderAuthoredProvider(rp.Matchers))
		}
	}

	proxyNames := make([]string, 0, len(sub.Proxies))
	for _, p := range sub.Proxies {
		proxyNames = append(proxyNames, p.Name)
	}

	var userinfo string
	if hasUsage {
		userinfo = formatUserinfo(sub.Up, sub.Down, sub.Total, sub.Expiry)
	}

	return nil, RenderSubscriptionOutput{
		UserID:                u.ID,
		UserName:              u.Name,
		Kind:                  string(kind),
		ConfigID:              version.ID,
		Revision:              version.Revision,
		Personal:              version.Personal,
		ProfileTitle:          profile.TitleFor(u.Name),
		Filename:              profile.FilenameFor(u.Name),
		UpdateInterval:        profile.UpdateInterval,
		SubscriptionUserinfo:  userinfo,
		ProxiesCount:          len(sub.Proxies),
		ProxyNames:            proxyNames,
		YAML:                  string(body),
		AuthoredRuleProviders: authored,
	}, nil
}

func formatUserinfo(up, down, total, expiryMs int64) string {
	s := fmt.Sprintf("upload=%d; download=%d; total=%d", up, down, total)
	if expiryMs > 0 {
		s += fmt.Sprintf("; expire=%d", expiryMs/1000)
	}

	return s
}

// ---- render_user_proxy_provider ---------------------------------------------

const (
	proxyProviderScopeAll     = "all"
	proxyProviderScopeGroup   = "group"
	proxyProviderScopeInbound = "inbound"
)

type RenderProxyProviderInput struct {
	UserID    *int64  `json:"user_id,omitempty" jsonschema:"Numeric user ID from subgen_list_users. Specify exactly one of user_id or user_name."`
	UserName  *string `json:"user_name,omitempty" jsonschema:"Exact user name (case-insensitive). Specify exactly one of user_id or user_name."`
	Kind      string  `json:"kind,omitempty" jsonschema:"Subscription format kind: mihomo (default)."`
	Scope     string  `json:"scope,omitempty" jsonschema:"Proxy-provider target scope: all (default, /proxies), group (/proxies/groups/{group_name}), or inbound (/proxies/inbounds/{inbound_id})."`
	GroupName string  `json:"group_name,omitempty" jsonschema:"Proxy-group name in the user's effective config (required when scope=group)."`
	InboundID *int64  `json:"inbound_id,omitempty" jsonschema:"Registered inbound ID referenced directly by a routing rule (required when scope=inbound)."`
}

type RenderProxyProviderOutput struct {
	UserID    int64  `json:"user_id"`
	UserName  string `json:"user_name"`
	Kind      string `json:"kind"`
	Scope     string `json:"scope"`
	GroupName string `json:"group_name,omitempty"`
	InboundID *int64 `json:"inbound_id,omitempty"`
	URL       string `json:"url"`
	YAML      string `json:"yaml"`
}

func (t *Tools) RenderUserProxyProvider(ctx context.Context, _ *mcp.CallToolRequest, in RenderProxyProviderInput) (*mcp.CallToolResult, RenderProxyProviderOutput, error) {
	kind, err := resolveKind(in.Kind)
	if err != nil {
		return nil, RenderProxyProviderOutput{}, err
	}

	scope := strings.TrimSpace(in.Scope)
	if scope == "" {
		scope = proxyProviderScopeAll
	}

	switch scope {
	case proxyProviderScopeAll, proxyProviderScopeGroup, proxyProviderScopeInbound:
	default:
		return nil, RenderProxyProviderOutput{}, mcpserver.ValidationError("scope must be one of: all, group, inbound", nil)
	}

	u, err := t.resolveUser(ctx, in.UserID, in.UserName)
	if err != nil {
		return nil, RenderProxyProviderOutput{}, err
	}

	base := strings.TrimRight(t.publicBase, "/")
	subTok := url.PathEscape(token.Make(t.secret, u.SubID))

	out := RenderProxyProviderOutput{
		UserID:   u.ID,
		UserName: u.Name,
		Kind:     string(kind),
		Scope:    scope,
	}

	switch scope {
	case proxyProviderScopeAll:
		aliases, err := t.routing.EffectiveInboundAliases(ctx, u.ID)
		if err != nil {
			return nil, RenderProxyProviderOutput{}, fmt.Errorf("routing.EffectiveInboundAliases: %w", err)
		}

		sub, _, err := t.fleet.Subscriber(ctx, *u)
		if err != nil {
			return nil, RenderProxyProviderOutput{}, fmt.Errorf("fleet.Subscriber: %w", err)
		}

		body, err := render.RenderAllProxies(sub, aliases)
		if err != nil {
			return nil, RenderProxyProviderOutput{}, fmt.Errorf("render.RenderAllProxies: %w", err)
		}

		out.URL = base + "/sub/" + string(kind) + "/" + subTok + "/proxies"
		out.YAML = string(body)

	case proxyProviderScopeGroup:
		groupName := strings.TrimSpace(in.GroupName)
		if groupName == "" {
			return nil, RenderProxyProviderOutput{}, mcpserver.ValidationError("group_name is required when scope=group", nil)
		}

		group, aliases, found, err := t.routing.GroupForProxies(ctx, u.ID, groupName)
		if err != nil {
			return nil, RenderProxyProviderOutput{}, fmt.Errorf("routing.GroupForProxies: %w", err)
		}

		if !found {
			return nil, RenderProxyProviderOutput{}, mcpserver.NotFoundError("proxy-group not found in user's effective config; call subgen_get_mihomo_config to inspect group names")
		}

		sub, _, err := t.fleet.Subscriber(ctx, *u)
		if err != nil {
			return nil, RenderProxyProviderOutput{}, fmt.Errorf("fleet.Subscriber: %w", err)
		}

		body, hasProvider, err := render.RenderGroupProxies(sub, group, aliases)
		if err != nil {
			return nil, RenderProxyProviderOutput{}, fmt.Errorf("render.RenderGroupProxies: %w", err)
		}

		if !hasProvider {
			return nil, RenderProxyProviderOutput{}, mcpserver.NotFoundError("proxy-group has no inbound members; no live proxy-provider is generated for this group")
		}

		out.GroupName = groupName
		out.URL = base + "/sub/" + string(kind) + "/" + subTok + "/proxies/groups/" + url.PathEscape(groupName)
		out.YAML = string(body)

	case proxyProviderScopeInbound:
		if in.InboundID == nil || *in.InboundID <= 0 {
			return nil, RenderProxyProviderOutput{}, mcpserver.ValidationError("inbound_id is required when scope=inbound", nil)
		}

		inboundID := *in.InboundID

		alias, found, err := t.routing.InboundProxyAlias(ctx, u.ID, inboundID)
		if err != nil {
			return nil, RenderProxyProviderOutput{}, fmt.Errorf("routing.InboundProxyAlias: %w", err)
		}

		if !found {
			return nil, RenderProxyProviderOutput{}, mcpserver.NotFoundError("inbound is not referenced by a direct routing rule or wrapped ordered fallback/relay group in user's effective config; call subgen_get_mihomo_config to inspect groups and rules")
		}

		sub, _, err := t.fleet.Subscriber(ctx, *u)
		if err != nil {
			return nil, RenderProxyProviderOutput{}, fmt.Errorf("fleet.Subscriber: %w", err)
		}

		var aliases map[int64]string
		if alias != "" {
			aliases = map[int64]string{inboundID: alias}
		}

		body, err := render.RenderInboundProxy(sub, inboundID, aliases)
		if err != nil {
			return nil, RenderProxyProviderOutput{}, fmt.Errorf("render.RenderInboundProxy: %w", err)
		}

		out.InboundID = utils.Ptr(inboundID)
		out.URL = base + "/sub/" + string(kind) + "/" + subTok + "/proxies/inbounds/" + strconv.FormatInt(inboundID, 10)
		out.YAML = string(body)
	}

	return nil, out, nil
}

// ---- render_user_rule_provider ----------------------------------------------

type RenderRuleProviderInput struct {
	UserID   *int64  `json:"user_id,omitempty" jsonschema:"Numeric user ID from subgen_list_users. Specify exactly one of user_id or user_name."`
	UserName *string `json:"user_name,omitempty" jsonschema:"Exact user name (case-insensitive). Specify exactly one of user_id or user_name."`
	Name     string  `json:"name" jsonschema:"Name of the authored rule-provider in the user's effective Mihomo config (external providers are not served here)."`
	Kind     string  `json:"kind,omitempty" jsonschema:"Subscription format kind: mihomo (default)."`
}

type RenderRuleProviderOutput struct {
	UserID   int64  `json:"user_id"`
	UserName string `json:"user_name"`
	Kind     string `json:"kind"`
	Name     string `json:"name"`
	URL      string `json:"url"`
	Content  string `json:"content"`
}

func (t *Tools) RenderUserRuleProvider(ctx context.Context, _ *mcp.CallToolRequest, in RenderRuleProviderInput) (*mcp.CallToolResult, RenderRuleProviderOutput, error) {
	kind, err := resolveKind(in.Kind)
	if err != nil {
		return nil, RenderRuleProviderOutput{}, err
	}

	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, RenderRuleProviderOutput{}, mcpserver.ValidationError("name is required", nil)
	}

	u, err := t.resolveUser(ctx, in.UserID, in.UserName)
	if err != nil {
		return nil, RenderRuleProviderOutput{}, err
	}

	matchers, found, err := t.routing.AuthoredRuleProviderMatchers(ctx, u.ID, name)
	if err != nil {
		return nil, RenderRuleProviderOutput{}, fmt.Errorf("routing.AuthoredRuleProviderMatchers: %w", err)
	}

	if !found {
		return nil, RenderRuleProviderOutput{}, mcpserver.NotFoundError("authored rule-provider not found in user's effective config; call subgen_get_mihomo_config to inspect authored providers")
	}

	base := strings.TrimRight(t.publicBase, "/")
	subTok := url.PathEscape(token.Make(t.secret, u.SubID))

	return nil, RenderRuleProviderOutput{
		UserID:   u.ID,
		UserName: u.Name,
		Kind:     string(kind),
		Name:     name,
		URL:      base + "/sub/" + string(kind) + "/" + subTok + "/rules/" + url.PathEscape(name),
		Content:  string(render.RenderAuthoredProvider(matchers)),
	}, nil
}

// ---- get_fleet_snapshot -----------------------------------------------------

type GetFleetSnapshotInput struct {
	IncludeProxies *bool `json:"include_proxies,omitempty" jsonschema:"Include the resolved proxies list per subscriber (defaults to true; set false for a smaller overview)."`
}

type FleetProxyOut struct {
	InboundID   int64  `json:"inbound_id"`
	Name        string `json:"name"`
	Kind        string `json:"kind"`
	Server      string `json:"server"`
	Port        int    `json:"port"`
	Network     string `json:"network,omitempty"`
	Security    string `json:"security,omitempty"`
	UDPDisabled bool   `json:"udp_disabled"`
}

type FleetSubscriberOut struct {
	UserID       *int64          `json:"user_id,omitempty"`
	SubID        string          `json:"sub_id"`
	Emails       []string        `json:"emails"`
	Up           int64           `json:"up"`
	Down         int64           `json:"down"`
	Total        int64           `json:"total"`
	Expiry       int64           `json:"expiry"`
	ProxiesCount int             `json:"proxies_count"`
	Proxies      []FleetProxyOut `json:"proxies,omitempty"`
}

type GetFleetSnapshotOutput struct {
	UnreachableNodes []string             `json:"unreachable_nodes"`
	SubscribersCount int                  `json:"subscribers_count"`
	Subscribers      []FleetSubscriberOut `json:"subscribers"`
}

func (t *Tools) GetFleetSnapshot(ctx context.Context, _ *mcp.CallToolRequest, in GetFleetSnapshotInput) (*mcp.CallToolResult, GetFleetSnapshotOutput, error) {
	includeProxies := in.IncludeProxies == nil || *in.IncludeProxies

	fl, err := t.fleet.Fleet(ctx)
	if err != nil {
		return nil, GetFleetSnapshotOutput{}, mcpserver.PanelUnreachableError("failed to collect fleet snapshot from panels")
	}

	usersList, err := t.users.List(ctx)
	if err != nil {
		return nil, GetFleetSnapshotOutput{}, fmt.Errorf("users.List: %w", err)
	}

	userIDBySub := make(map[string]int64, len(usersList))
	for _, u := range usersList {
		userIDBySub[u.SubID] = u.ID
	}

	subIDs := fl.SubIDs()
	sort.Strings(subIDs)

	subs := make([]FleetSubscriberOut, 0, len(subIDs))
	for _, sid := range subIDs {
		sub := fl.Sub(sid)
		if sub == nil {
			continue
		}

		emails := make([]string, len(sub.Emails))
		copy(emails, sub.Emails)

		item := FleetSubscriberOut{
			SubID:        sid,
			Emails:       emails,
			Up:           sub.Up,
			Down:         sub.Down,
			Total:        sub.Total,
			Expiry:       sub.Expiry,
			ProxiesCount: len(sub.Proxies),
		}

		if uid, ok := userIDBySub[sid]; ok {
			item.UserID = utils.Ptr(uid)
		}

		if includeProxies {
			proxies := make([]FleetProxyOut, 0, len(sub.Proxies))
			for _, p := range sub.Proxies {
				po := FleetProxyOut{
					InboundID:   p.InboundID,
					Name:        p.Name,
					UDPDisabled: p.UDPDisabled,
				}

				switch {
				case p.VLESS != nil:
					po.Kind = entity.InboundKindVLESS
					po.Server = p.VLESS.Server
					po.Port = p.VLESS.Port
					po.Network = p.VLESS.Network
					po.Security = p.VLESS.Security
				case p.Hysteria2 != nil:
					po.Kind = entity.InboundKindHysteria2
					po.Server = p.Hysteria2.Server
					po.Port = p.Hysteria2.Port
				}

				proxies = append(proxies, po)
			}

			item.Proxies = proxies
		}

		subs = append(subs, item)
	}

	unreachable := fl.UnreachableNodes
	if unreachable == nil {
		unreachable = []string{}
	}

	return nil, GetFleetSnapshotOutput{
		UnreachableNodes: unreachable,
		SubscribersCount: len(subs),
		Subscribers:      subs,
	}, nil
}
