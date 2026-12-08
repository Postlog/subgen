// Package users registers the 7 user management and provisioning MCP tools
// (list_users, get_user, get_users_live, create_user, edit_user, delete_user, recreate_user).
package users

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/postlog/subgen/internal/entity"
	mcpserver "github.com/postlog/subgen/internal/mcp/server"
	"github.com/postlog/subgen/internal/utils"
)

const (
	defaultPerPage = 50
	maxPerPage     = 200
)

// Tools groups all user directory and provisioning MCP handlers.
type Tools struct {
	users  usersRepo
	ops    usersUseCase
	links  subLinksService
	fleet  fleetService
	status substatusService
}

// New constructs the users MCP toolset.
func New(users usersRepo, ops usersUseCase, links subLinksService, fleet fleetService, status substatusService) *Tools {
	return &Tools{users: users, ops: ops, links: links, fleet: fleet, status: status}
}

// Register adds all 7 user tools to the MCP server.
func (t *Tools) Register(s *mcp.Server) {
	mcpserver.AddScopedTool(
		s,
		&mcp.Tool{
			Name:        "subgen_list_users",
			Description: "List users with optional substring name query, inbound_ids filter, pagination, and optional subscription links (include_links defaults to false).",
			InputSchema: mcpserver.InputSchemaFor[ListUsersInput](
				mcpserver.SetMin([]string{"page"}, 1),
				mcpserver.SetIntBounds([]string{"per_page"}, 1, maxPerPage),
			),
			Annotations: &mcp.ToolAnnotations{
				Title:           "List users",
				ReadOnlyHint:    true,
				DestructiveHint: utils.Ptr(false),
				IdempotentHint:  true,
				OpenWorldHint:   utils.Ptr(false),
			},
		},
		entity.MCPScopeRead,
		t.ListUsers,
	)

	mcpserver.AddScopedTool(
		s,
		&mcp.Tool{
			Name:        "subgen_get_user",
			Description: "Get one user by id or exact name, including sub_id, connections, custom config status, and subscription links.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Get user",
				ReadOnlyHint:    true,
				DestructiveHint: utils.Ptr(false),
				IdempotentHint:  true,
				OpenWorldHint:   utils.Ptr(false),
			},
		},
		entity.MCPScopeRead,
		t.GetUser,
	)

	mcpserver.AddScopedTool(
		s,
		&mcp.Tool{
			Name:        "subgen_get_users_live",
			Description: "Return live 3x-ui traffic counters and missing-client health observations for users.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Get users live stats",
				ReadOnlyHint:    true,
				DestructiveHint: utils.Ptr(false),
				IdempotentHint:  true,
				OpenWorldHint:   utils.Ptr(true),
			},
		},
		entity.MCPScopeRead,
		t.GetUsersLive,
	)

	mcpserver.AddScopedTool(
		s,
		&mcp.Tool{
			Name:        "subgen_create_user",
			Description: "Create a new subscriber and assign inbounds (VLESS inbounds are provisioned on their 3x-ui panels; Hysteria2 inbounds are stored in subgen only).",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Create user",
				DestructiveHint: utils.Ptr(false),
				OpenWorldHint:   utils.Ptr(true),
			},
		},
		entity.MCPScopeWrite,
		t.CreateUser,
	)

	mcpserver.AddScopedTool(
		s,
		&mcp.Tool{
			Name:        "subgen_edit_user",
			Description: "Patch a user's assigned inbound_ids and/or description and reconcile 3x-ui panels. Omitted fields are preserved; empty description clears it.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Edit user",
				DestructiveHint: utils.Ptr(false),
				IdempotentHint:  true,
				OpenWorldHint:   utils.Ptr(true),
			},
		},
		entity.MCPScopeWrite,
		t.EditUser,
	)

	mcpserver.AddScopedTool(
		s,
		&mcp.Tool{
			Name:        "subgen_delete_user",
			Description: "Delete a user from subgen and best-effort remove their client from every 3x-ui panel.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Delete user",
				IdempotentHint:  true,
				DestructiveHint: utils.Ptr(true),
				OpenWorldHint:   utils.Ptr(true),
			},
		},
		entity.MCPScopeWrite,
		t.DeleteUser,
	)

	mcpserver.AddScopedTool(
		s,
		&mcp.Tool{
			Name:        "subgen_recreate_user",
			Description: "Force re-bind a user's 3x-ui panel clients across all assigned panels to fix drift.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Recreate user panel bindings",
				DestructiveHint: utils.Ptr(true),
				OpenWorldHint:   utils.Ptr(true),
			},
		},
		entity.MCPScopeWrite,
		t.RecreateUser,
	)
}

// ---- shared DTOs ------------------------------------------------------------

type SubLinkOut struct {
	Title string `json:"title"`
	Value string `json:"value"`
}

type UserInboundOut struct {
	ID               int64  `json:"id"`
	NodeID           int64  `json:"node_id"`
	NodeName         string `json:"node_name"`
	Name             string `json:"name"`
	Port             int    `json:"port"`
	Kind             string `json:"kind"`
	ProvisionPending bool   `json:"provision_pending"`
}

type UserSubscriptionSummary struct {
	CurrentClients  int          `json:"current_clients"`
	ObservedClients int          `json:"observed_clients"`
	Links           []SubLinkOut `json:"links,omitempty"`
}

func toSubLinks(in []entity.SubLink) []SubLinkOut {
	out := make([]SubLinkOut, 0, len(in))
	for _, l := range in {
		out = append(out, SubLinkOut{Title: l.Title, Value: l.Value})
	}

	return out
}

// ---- list_users -------------------------------------------------------------

type ListUsersInput struct {
	Query        string  `json:"query,omitempty" jsonschema:"Optional case-insensitive substring filter on user name."`
	InboundIDs   []int64 `json:"inbound_ids,omitempty" jsonschema:"Optional filter returning only users assigned to at least one of these inbound IDs."`
	Page         int     `json:"page,omitempty" jsonschema:"1-based page number (defaults to 1)."`
	PerPage      int     `json:"per_page,omitempty" jsonschema:"Items per page (defaults to 50, max 200)."`
	IncludeLinks bool    `json:"include_links,omitempty" jsonschema:"Include subscription URLs in each item (defaults to false to keep list responses compact and avoid leaking links)."`
}

type UserListItem struct {
	ID              int64                   `json:"id"`
	Name            string                  `json:"name"`
	Description     *string                 `json:"description,omitempty"`
	CreatedAt       int64                   `json:"created_at"`
	HasCustomConfig bool                    `json:"has_custom_config"`
	Inbounds        []UserInboundOut        `json:"inbounds"`
	Subscription    UserSubscriptionSummary `json:"subscription"`
}

type ListUsersOutput struct {
	Users   []UserListItem `json:"users"`
	Total   int64          `json:"total"`
	Page    int            `json:"page"`
	PerPage int            `json:"per_page"`
	HasMore bool           `json:"has_more"`
}

func (t *Tools) ListUsers(ctx context.Context, _ *mcp.CallToolRequest, in ListUsersInput) (*mcp.CallToolResult, ListUsersOutput, error) {
	pageNum := in.Page
	if pageNum < 1 {
		pageNum = 1
	}

	perPage := in.PerPage
	if perPage < 1 {
		perPage = defaultPerPage
	}

	if perPage > maxPerPage {
		perPage = maxPerPage
	}

	page, err := t.users.ListPage(ctx, entity.UserListParams{
		NameQuery:  strings.TrimSpace(in.Query),
		InboundIDs: in.InboundIDs,
		Limit:      perPage,
		Offset:     (pageNum - 1) * perPage,
	})
	if err != nil {
		return nil, ListUsersOutput{}, fmt.Errorf("users.ListPage: %w", err)
	}

	var counts map[int64]entity.SubscriptionClientCounts
	if len(page.Users) > 0 {
		counts, err = t.status.ClientCounts(ctx, page.Users)
		if err != nil {
			return nil, ListUsersOutput{}, fmt.Errorf("substatus.ClientCounts: %w", err)
		}
	}

	var linksByUser map[int64][]entity.SubLink
	if in.IncludeLinks && len(page.Users) > 0 {
		linksByUser, err = t.links.Links(ctx, page.Users)
		if err != nil {
			return nil, ListUsersOutput{}, fmt.Errorf("sublinks.Links: %w", err)
		}
	}

	items := make([]UserListItem, 0, len(page.Users))
	for _, u := range page.Users {
		inbs := make([]UserInboundOut, 0, len(u.Connections))
		for _, c := range u.Connections {
			inbs = append(inbs, UserInboundOut{
				ID:               c.InboundID,
				NodeID:           c.NodeID,
				NodeName:         c.Node,
				Name:             c.Name,
				Port:             c.Port,
				Kind:             c.Kind,
				ProvisionPending: c.ProvisionPending,
			})
		}

		c := counts[u.ID]

		subSummary := UserSubscriptionSummary{
			CurrentClients:  c.Current,
			ObservedClients: c.Observed,
		}
		if in.IncludeLinks {
			subSummary.Links = toSubLinks(linksByUser[u.ID])
		}

		items = append(items, UserListItem{
			ID:              u.ID,
			Name:            u.Name,
			Description:     u.Description,
			CreatedAt:       u.CreatedAt,
			HasCustomConfig: u.HasCustomConfig,
			Inbounds:        inbs,
			Subscription:    subSummary,
		})
	}

	return nil, ListUsersOutput{
		Users:   items,
		Total:   page.Total,
		Page:    pageNum,
		PerPage: perPage,
		HasMore: int64(pageNum*perPage) < page.Total,
	}, nil
}

// ---- get_user ---------------------------------------------------------------

type GetUserInput struct {
	ID   *int64  `json:"id,omitempty" jsonschema:"Numeric user ID from subgen_list_users. Specify exactly one of id or name."`
	Name *string `json:"name,omitempty" jsonschema:"Exact user name (case-insensitive). Specify exactly one of id or name."`
}

type UserConnectionOut struct {
	ID               int64  `json:"id"`
	InboundID        int64  `json:"inbound_id"`
	NodeID           int64  `json:"node_id"`
	NodeName         string `json:"node_name"`
	InboundName      string `json:"inbound_name"`
	Port             int    `json:"port"`
	Kind             string `json:"kind"`
	ProvisionPending bool   `json:"provision_pending"`
	CreatedAt        int64  `json:"created_at"`
}

type UserDetailOut struct {
	ID              int64                   `json:"id"`
	Name            string                  `json:"name"`
	SubID           string                  `json:"sub_id"`
	Description     *string                 `json:"description,omitempty"`
	CreatedAt       int64                   `json:"created_at"`
	HasCustomConfig bool                    `json:"has_custom_config"`
	Connections     []UserConnectionOut     `json:"connections"`
	Subscription    UserSubscriptionSummary `json:"subscription"`
}

type GetUserOutput struct {
	User UserDetailOut `json:"user"`
}

func (t *Tools) GetUser(ctx context.Context, _ *mcp.CallToolRequest, in GetUserInput) (*mcp.CallToolResult, GetUserOutput, error) {
	hasID := in.ID != nil && *in.ID > 0
	hasName := in.Name != nil && strings.TrimSpace(*in.Name) != ""

	if hasID == hasName {
		return nil, GetUserOutput{}, mcpserver.ValidationError("specify exactly one of id or name", nil)
	}

	var (
		u   *entity.User
		err error
	)

	if hasID {
		u, err = t.users.Get(ctx, *in.ID)
	} else {
		u, err = t.users.GetByName(ctx, strings.ToLower(strings.TrimSpace(*in.Name)))
	}

	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || errors.Is(err, entity.ErrUserNotFound) {
			return nil, GetUserOutput{}, mcpserver.NotFoundError("user not found; call subgen_list_users to discover valid user IDs and names")
		}

		return nil, GetUserOutput{}, fmt.Errorf("users.Get: %w", err)
	}

	counts, err := t.status.ClientCounts(ctx, []entity.User{*u})
	if err != nil {
		return nil, GetUserOutput{}, fmt.Errorf("substatus.ClientCounts: %w", err)
	}

	linksMap, err := t.links.Links(ctx, []entity.User{*u})
	if err != nil {
		return nil, GetUserOutput{}, fmt.Errorf("sublinks.Links: %w", err)
	}

	conns := make([]UserConnectionOut, 0, len(u.Connections))
	for _, c := range u.Connections {
		conns = append(conns, UserConnectionOut{
			ID:               c.ID,
			InboundID:        c.InboundID,
			NodeID:           c.NodeID,
			NodeName:         c.Node,
			InboundName:      c.Name,
			Port:             c.Port,
			Kind:             c.Kind,
			ProvisionPending: c.ProvisionPending,
			CreatedAt:        c.CreatedAt,
		})
	}

	c := counts[u.ID]

	return nil, GetUserOutput{
		User: UserDetailOut{
			ID:              u.ID,
			Name:            u.Name,
			SubID:           u.SubID,
			Description:     u.Description,
			CreatedAt:       u.CreatedAt,
			HasCustomConfig: u.HasCustomConfig,
			Connections:     conns,
			Subscription: UserSubscriptionSummary{
				CurrentClients:  c.Current,
				ObservedClients: c.Observed,
				Links:           toSubLinks(linksMap[u.ID]),
			},
		},
	}, nil
}

// ---- get_users_live ---------------------------------------------------------

type GetUsersLiveInput struct {
	UserIDs []int64 `json:"user_ids,omitempty" jsonschema:"Optional list of user IDs to inspect; omit to inspect all users."`
	Refresh bool    `json:"refresh,omitempty" jsonschema:"When true, bypass the short fleet observation cache (subject to a 5s server-side cooldown) to fetch fresh counters from 3x-ui panels."`
}

type UserLiveStats struct {
	Up     int64 `json:"up"`
	Down   int64 `json:"down"`
	Total  int64 `json:"total"`
	Expiry int64 `json:"expiry"`
}

type UserLiveObservation struct {
	UserID            int64          `json:"user_id"`
	UserName          string         `json:"user_name"`
	TrafficStatus     string         `json:"traffic_status"`
	MissingInboundIDs []int64        `json:"missing_inbound_ids"`
	Stats             *UserLiveStats `json:"stats,omitempty"`
}

type GetUsersLiveOutput struct {
	UnreachableNodes []string              `json:"unreachable_nodes"`
	Observations     []UserLiveObservation `json:"observations"`
}

func (t *Tools) GetUsersLive(ctx context.Context, _ *mcp.CallToolRequest, in GetUsersLiveInput) (*mcp.CallToolResult, GetUsersLiveOutput, error) {
	if in.Refresh {
		t.fleet.InvalidateObservationsThrottled()
	}

	var (
		list []entity.User
		err  error
	)

	if len(in.UserIDs) > 0 {
		list, err = t.users.ListByIDs(ctx, in.UserIDs)
	} else {
		list, err = t.users.List(ctx)
	}

	if err != nil {
		return nil, GetUsersLiveOutput{}, fmt.Errorf("users.List: %w", err)
	}

	out := GetUsersLiveOutput{
		UnreachableNodes: []string{},
		Observations:     make([]UserLiveObservation, 0, len(list)),
	}
	if len(list) == 0 {
		return nil, out, nil
	}

	fl, err := t.fleet.PanelFleet(ctx)
	if err != nil {
		return nil, GetUsersLiveOutput{}, fmt.Errorf("fleet.PanelFleet: %w", err)
	}

	out.UnreachableNodes = append(out.UnreachableNodes, fl.UnreachableNodes...)

	for _, u := range list {
		obs := UserLiveObservation{
			UserID:            u.ID,
			UserName:          u.Name,
			MissingInboundIDs: []int64{},
		}

		var observed, unobserved int

		for _, conn := range u.Connections {
			if conn.Kind == entity.InboundKindHysteria2 {
				continue
			}

			if _, ok := fl.ClientsByInbound[conn.InboundID]; !ok {
				unobserved++
				continue
			}

			observed++

			if fl.ClientMissing(conn.InboundID, u.Name) {
				obs.MissingInboundIDs = append(obs.MissingInboundIDs, conn.InboundID)
			}
		}

		sub := fl.Sub(u.SubID)

		switch {
		case observed+unobserved == 0:
			obs.TrafficStatus = "unmetered"
		case observed == 0 || sub == nil:
			obs.TrafficStatus = "unavailable"
		default:
			obs.Stats = &UserLiveStats{
				Up:     sub.Up,
				Down:   sub.Down,
				Total:  sub.Total,
				Expiry: sub.Expiry,
			}

			obs.TrafficStatus = "complete"
			if unobserved > 0 {
				obs.TrafficStatus = "partial"
			}
		}

		out.Observations = append(out.Observations, obs)
	}

	return nil, out, nil
}

// ---- create_user ------------------------------------------------------------

type CreateUserInput struct {
	Name        string  `json:"name" jsonschema:"Unique subscriber nickname (lowercase letters, digits, hyphens, underscores)."`
	InboundIDs  []int64 `json:"inbound_ids" jsonschema:"Non-empty list of registered inbound IDs from subgen_list_nodes to assign to this user."`
	Description *string `json:"description,omitempty" jsonschema:"Optional operator note describing this user."`
}

type CreatedUserOut struct {
	ID          int64        `json:"id"`
	Name        string       `json:"name"`
	SubID       string       `json:"sub_id"`
	Description *string      `json:"description,omitempty"`
	InboundIDs  []int64      `json:"inbound_ids"`
	Links       []SubLinkOut `json:"links"`
}

type CreateUserOutput struct {
	User                 CreatedUserOut `json:"user"`
	ProvisioningWarnings []string       `json:"provisioning_warnings,omitempty"`
}

func (t *Tools) CreateUser(ctx context.Context, _ *mcp.CallToolRequest, in CreateUserInput) (*mcp.CallToolResult, CreateUserOutput, error) {
	u, err := t.ops.CreateUser(ctx, entity.UserCreateParams{
		Name:        in.Name,
		InboundIDs:  in.InboundIDs,
		Description: in.Description,
	})
	if err != nil && u == nil {
		return nil, CreateUserOutput{}, mapUserError(err)
	}

	var warnings []string
	if err != nil {
		warnings = []string{err.Error()}
	}

	linksMap, linkErr := t.links.Links(ctx, []entity.User{*u})
	if linkErr != nil {
		return nil, CreateUserOutput{}, fmt.Errorf("sublinks.Links: %w", linkErr)
	}

	inbIDs := make([]int64, 0, len(u.Connections))
	for _, c := range u.Connections {
		inbIDs = append(inbIDs, c.InboundID)
	}

	return nil, CreateUserOutput{
		User: CreatedUserOut{
			ID:          u.ID,
			Name:        u.Name,
			SubID:       u.SubID,
			Description: u.Description,
			InboundIDs:  inbIDs,
			Links:       toSubLinks(linksMap[u.ID]),
		},
		ProvisioningWarnings: warnings,
	}, nil
}

// ---- edit_user --------------------------------------------------------------

type EditUserInput struct {
	ID          int64   `json:"id" jsonschema:"Numeric user ID to update."`
	InboundIDs  []int64 `json:"inbound_ids,omitempty" jsonschema:"Complete replacement list of assigned inbound IDs (omit to keep current assignments)."`
	Description *string `json:"description,omitempty" jsonschema:"New operator note (omit to preserve; pass empty string to clear)."`
}

type EditedUserOut struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	Description *string `json:"description,omitempty"`
	InboundIDs  []int64 `json:"inbound_ids"`
}

type EditUserOutput struct {
	Updated bool          `json:"updated"`
	User    EditedUserOut `json:"user"`
}

func (t *Tools) EditUser(ctx context.Context, _ *mcp.CallToolRequest, in EditUserInput) (*mcp.CallToolResult, EditUserOutput, error) {
	if in.InboundIDs == nil && in.Description == nil {
		return nil, EditUserOutput{}, mcpserver.ValidationError("specify at least one of inbound_ids or description", nil)
	}

	existing, err := t.users.Get(ctx, in.ID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || errors.Is(err, entity.ErrUserNotFound) {
			return nil, EditUserOutput{}, mcpserver.NotFoundError("user not found; call subgen_list_users to discover valid user IDs")
		}

		return nil, EditUserOutput{}, fmt.Errorf("users.Get: %w", err)
	}

	inboundIDs := in.InboundIDs
	if inboundIDs == nil {
		inboundIDs = make([]int64, 0, len(existing.Connections))
		for _, c := range existing.Connections {
			inboundIDs = append(inboundIDs, c.InboundID)
		}
	}

	desc := existing.Description
	if in.Description != nil {
		desc = in.Description
	}

	if err := t.ops.EditUser(ctx, entity.UserEditParams{
		ID:          in.ID,
		InboundIDs:  inboundIDs,
		Description: desc,
	}); err != nil {
		return nil, EditUserOutput{}, mapUserErrorOrPartial(err)
	}

	updated, err := t.users.Get(ctx, in.ID)
	if err != nil {
		return nil, EditUserOutput{}, fmt.Errorf("users.Get updated: %w", err)
	}

	outIDs := make([]int64, 0, len(updated.Connections))
	for _, c := range updated.Connections {
		outIDs = append(outIDs, c.InboundID)
	}

	return nil, EditUserOutput{
		Updated: true,
		User: EditedUserOut{
			ID:          updated.ID,
			Name:        updated.Name,
			Description: updated.Description,
			InboundIDs:  outIDs,
		},
	}, nil
}

// ---- delete_user ------------------------------------------------------------

type DeleteUserInput struct {
	ID int64 `json:"id" jsonschema:"Numeric user ID to delete."`
}

type DeleteUserOutput struct {
	Deleted bool  `json:"deleted"`
	ID      int64 `json:"id"`
}

func (t *Tools) DeleteUser(ctx context.Context, _ *mcp.CallToolRequest, in DeleteUserInput) (*mcp.CallToolResult, DeleteUserOutput, error) {
	if err := t.ops.DeleteUser(ctx, in.ID); err != nil {
		return nil, DeleteUserOutput{}, mapUserError(err)
	}

	return nil, DeleteUserOutput{Deleted: true, ID: in.ID}, nil
}

// ---- recreate_user ----------------------------------------------------------

type RecreateUserInput struct {
	ID int64 `json:"id" jsonschema:"Numeric user ID whose VLESS credentials should be rotated and re-provisioned on all assigned 3x-ui panels."`
}

type RecreateUserOutput struct {
	Recreated bool  `json:"recreated"`
	UserID    int64 `json:"user_id"`
}

func (t *Tools) RecreateUser(ctx context.Context, _ *mcp.CallToolRequest, in RecreateUserInput) (*mcp.CallToolResult, RecreateUserOutput, error) {
	if err := t.ops.RecreateUser(ctx, in.ID); err != nil {
		return nil, RecreateUserOutput{}, mapUserErrorOrPartial(err)
	}

	return nil, RecreateUserOutput{Recreated: true, UserID: in.ID}, nil
}

// ---- error mapping ----------------------------------------------------------

func mapUserError(err error) error {
	var existsErr entity.PanelClientExistsError

	switch {
	case errors.As(err, &existsErr):
		return mcpserver.ConflictError(existsErr.Error())
	case errors.Is(err, entity.ErrNameTaken):
		return mcpserver.ConflictError("a user with this name already exists; call subgen_list_users to inspect existing users")
	case errors.Is(err, entity.ErrUserNotFound), errors.Is(err, sql.ErrNoRows):
		return mcpserver.NotFoundError("user not found; call subgen_list_users to discover valid user IDs and names")
	case errors.Is(err, entity.ErrInboundNotFound):
		return mcpserver.NotFoundError("one or more inbound_ids do not exist; call subgen_list_nodes to inspect valid inbound IDs")
	case errors.Is(err, entity.ErrNodeNotFound):
		return mcpserver.NotFoundError("target node not found; call subgen_list_nodes to discover valid nodes")
	case errors.Is(err, entity.ErrInvalidUserName),
		errors.Is(err, entity.ErrNoConnectionSelected),
		errors.Is(err, entity.ErrDescriptionTooLong),
		errors.Is(err, entity.ErrIncompatibleFlows):
		return mcpserver.ValidationError(err.Error(), nil)
	default:
		return err
	}
}

func mapUserErrorOrPartial(err error) error {
	mapped := mapUserError(err)

	var te *mcpserver.ToolError
	if errors.As(mapped, &te) {
		return mapped
	}

	return mcpserver.PartialFailureError("panel provisioning failed on one or more nodes", map[string]any{
		"detail": err.Error(),
	})
}
