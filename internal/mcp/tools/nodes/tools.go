// Package nodes registers the 6 node and inbound MCP tools (list_nodes, get_node,
// save_node, delete_node, import_node_vless, probe_node).
package nodes

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/postlog/subgen/internal/entity"
	mcpserver "github.com/postlog/subgen/internal/mcp/server"
	"github.com/postlog/subgen/internal/utils"
)

// Tools groups all node/inbound MCP handlers.
type Tools struct {
	repo  nodesRepo
	svc   nodesService
	panel panelService
}

// New constructs the nodes MCP toolset.
func New(repo nodesRepo, svc nodesService, panel panelService) *Tools {
	return &Tools{repo: repo, svc: svc, panel: panel}
}

// Register adds all 6 node tools to the MCP server with their scopes and annotations.
func (t *Tools) Register(s *mcp.Server) {
	mcpserver.AddScopedTool(
		s,
		&mcp.Tool{
			Name:        "subgen_list_nodes",
			Description: "List all registered VPN nodes and their inbounds (3x-ui Bearer tokens are never returned).",
			Annotations: &mcp.ToolAnnotations{
				Title:           "List nodes",
				ReadOnlyHint:    true,
				DestructiveHint: utils.Ptr(false),
				IdempotentHint:  true,
				OpenWorldHint:   utils.Ptr(false),
			},
		},
		entity.MCPScopeRead,
		t.ListNodes,
	)

	mcpserver.AddScopedTool(
		s,
		&mcp.Tool{
			Name:        "subgen_get_node",
			Description: "Get one node by id or exact name, including per-inbound assigned user counts (never returns 3x-ui token).",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Get node",
				ReadOnlyHint:    true,
				DestructiveHint: utils.Ptr(false),
				IdempotentHint:  true,
				OpenWorldHint:   utils.Ptr(false),
			},
		},
		entity.MCPScopeRead,
		t.GetNode,
	)

	mcpserver.AddScopedTool(
		s,
		&mcp.Tool{
			Name:        "subgen_save_node",
			Description: "Create (id omitted or 0) or update a VPN node and its inbounds. Replaces the node's inbound list with the provided inbounds array. Changing panel_base_url or panel_base_path on an existing node requires supplying a new token.",
			InputSchema: mcpserver.InputSchemaFor[SaveNodeInput](
				mcpserver.SetEnum([]string{"inbounds", "kind"}, entity.InboundKindVLESS, entity.InboundKindHysteria2),
				mcpserver.SetIntBounds([]string{"inbounds", "port"}, 1, 65535),
				mcpserver.SetIntBounds([]string{"inbounds", "public_port"}, 0, 65535),
				mcpserver.SetEnum([]string{"inbounds", "vless", "network"}, "tcp", "ws", "grpc", entity.NetworkXHTTP),
				mcpserver.SetEnum([]string{"inbounds", "vless", "security"}, "none", "tls", "reality"),
				mcpserver.SetEnum([]string{"inbounds", "hysteria2", "obfs"}, "salamander"),
				mcpserver.SetEnum([]string{"inbounds", "options", "type"},
					string(entity.ProxyOptionString), string(entity.ProxyOptionInt), string(entity.ProxyOptionBool)),
			),
			Annotations: &mcp.ToolAnnotations{
				Title:           "Save node",
				IdempotentHint:  true,
				DestructiveHint: utils.Ptr(true),
				OpenWorldHint:   utils.Ptr(true),
			},
		},
		entity.MCPScopeAdmin,
		t.SaveNode,
	)

	mcpserver.AddScopedTool(
		s,
		&mcp.Tool{
			Name:        "subgen_delete_node",
			Description: "Delete a node by id. Fails with referenced if any inbound is still assigned to users or referenced by mihomo configs.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Delete node",
				IdempotentHint:  true,
				DestructiveHint: utils.Ptr(true),
				OpenWorldHint:   utils.Ptr(false),
			},
		},
		entity.MCPScopeAdmin,
		t.DeleteNode,
	)

	mcpserver.AddScopedTool(
		s,
		&mcp.Tool{
			Name:        "subgen_import_node_vless",
			Description: "Live-read VLESS transport/security settings and panel-mapped options from a 3x-ui panel for a given port without saving.",
			InputSchema: mcpserver.InputSchemaFor[ImportNodeVLESSInput](
				mcpserver.SetIntBounds([]string{"port"}, 1, 65535),
				mcpserver.SetEnum([]string{"options", "type"},
					string(entity.ProxyOptionString), string(entity.ProxyOptionInt), string(entity.ProxyOptionBool)),
			),
			Annotations: &mcp.ToolAnnotations{
				Title:           "Import VLESS settings from panel",
				ReadOnlyHint:    true,
				DestructiveHint: utils.Ptr(false),
				IdempotentHint:  true,
				OpenWorldHint:   utils.Ptr(true),
			},
		},
		entity.MCPScopeAdmin,
		t.ImportNodeVLESS,
	)

	mcpserver.AddScopedTool(
		s,
		&mcp.Tool{
			Name:        "subgen_probe_node",
			Description: "Probe a registered node's 3x-ui panel for reachability, version compatibility, live panel inbounds, and drift against registered inbounds.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Probe node panel",
				ReadOnlyHint:    true,
				DestructiveHint: utils.Ptr(false),
				IdempotentHint:  true,
				OpenWorldHint:   utils.Ptr(true),
			},
		},
		entity.MCPScopeRead,
		t.ProbeNode,
	)
}

// ---- list_nodes -------------------------------------------------------------

type ListNodesInput struct{}

type ListNodesOutput struct {
	Nodes []NodeOut `json:"nodes"`
}

func (t *Tools) ListNodes(ctx context.Context, _ *mcp.CallToolRequest, _ ListNodesInput) (*mcp.CallToolResult, ListNodesOutput, error) {
	list, err := t.repo.List(ctx)
	if err != nil {
		return nil, ListNodesOutput{}, fmt.Errorf("nodes.List: %w", err)
	}

	out := make([]NodeOut, 0, len(list))
	for _, n := range list {
		out = append(out, nodeToOut(n, nil))
	}

	return nil, ListNodesOutput{Nodes: out}, nil
}

// ---- get_node ---------------------------------------------------------------

type GetNodeInput struct {
	ID   *int64  `json:"id,omitempty" jsonschema:"Numeric node ID from subgen_list_nodes. Specify exactly one of id or name."`
	Name *string `json:"name,omitempty" jsonschema:"Exact node name. Specify exactly one of id or name."`
}

type GetNodeOutput struct {
	Node NodeOut `json:"node"`
}

func (t *Tools) GetNode(ctx context.Context, _ *mcp.CallToolRequest, in GetNodeInput) (*mcp.CallToolResult, GetNodeOutput, error) {
	hasID := in.ID != nil && *in.ID > 0
	hasName := in.Name != nil && strings.TrimSpace(*in.Name) != ""

	if hasID == hasName {
		return nil, GetNodeOutput{}, mcpserver.ValidationError("specify exactly one of id or name", nil)
	}

	var (
		n   *entity.Node
		err error
	)

	if hasID {
		n, err = t.repo.Get(ctx, *in.ID)
	} else {
		n, err = t.repo.GetByName(ctx, strings.TrimSpace(*in.Name))
	}

	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || errors.Is(err, entity.ErrNodeNotFound) {
			return nil, GetNodeOutput{}, mcpserver.NotFoundError("node not found; call subgen_list_nodes to discover valid node IDs and names")
		}

		return nil, GetNodeOutput{}, fmt.Errorf("nodes.Get: %w", err)
	}

	counts, err := t.repo.InboundUserCounts(ctx, n.ID)
	if err != nil {
		return nil, GetNodeOutput{}, fmt.Errorf("nodes.InboundUserCounts: %w", err)
	}

	return nil, GetNodeOutput{Node: nodeToOut(*n, counts)}, nil
}

// ---- save_node --------------------------------------------------------------

type SaveInboundInput struct {
	ID          int64              `json:"id,omitempty" jsonschema:"Existing inbound ID when updating a node; omit or pass 0 for a new inbound."`
	Name        string             `json:"name" jsonschema:"Fleet-wide unique proxy label (ASCII letters, digits, hyphens, spaces, or country flag emojis)."`
	Port        int                `json:"port" jsonschema:"Listening port on 3x-ui panel or Hysteria2 daemon (1-65535). For kind=vless this must match the 3x-ui inbound port."`
	PublicPort  int                `json:"public_port,omitempty" jsonschema:"Optional client-facing port override rendered in subscriptions (0 or omitted uses port; 1-65535 overrides it, e.g. 443 behind an L4 SNI proxy)."`
	Kind        string             `json:"kind,omitempty" jsonschema:"Inbound protocol kind: vless (default, panel-managed on 3x-ui) or hysteria2 (stored in subgen only)."`
	UDP         *bool              `json:"udp,omitempty" jsonschema:"Enable UDP relay in rendered Mihomo proxy (defaults to true on create; hysteria2 requires true)."`
	VLESS       *VlessSettings     `json:"vless,omitempty" jsonschema:"Explicit VLESS transport/security settings (ignored when import_vless=true)."`
	ImportVLESS bool               `json:"import_vless,omitempty" jsonschema:"When true on a vless inbound, fetch VLESS settings and panel-mapped options live from the 3x-ui panel on save."`
	Hysteria2   *Hysteria2Settings `json:"hysteria2,omitempty" jsonschema:"Required credentials and tuning when kind=hysteria2; must be omitted for kind=vless."`
	Options     []ProxyOption      `json:"options,omitempty" jsonschema:"Extra dot-path Mihomo proxy options merged over protocol core fields."`
}

type SaveNodeInput struct {
	ID            int64              `json:"id,omitempty" jsonschema:"Existing node ID to update; omit or pass 0 to create a new node."`
	Name          string             `json:"name" jsonschema:"Unique node display name."`
	VPNHost       string             `json:"vpn_host" jsonschema:"Public hostname or IP that VPN clients connect to (rendered as server in Mihomo proxies)."`
	PanelBaseURL  string             `json:"panel_base_url" jsonschema:"3x-ui panel origin URL (e.g. https://panel.example.com:61001)."`
	PanelBasePath string             `json:"panel_base_path" jsonschema:"3x-ui panel base path starting with / (e.g. / or /secretpath)."`
	Token         string             `json:"token,omitempty" jsonschema:"3x-ui API Bearer token. Required on create and whenever panel_base_url or panel_base_path changes on update; omit on edit to keep existing token."`
	ProxyIDs      []int64            `json:"proxy_ids,omitempty" jsonschema:"Optional outbound proxy IDs from subgen_list_proxies to route 3x-ui panel API requests through. Omit on update to preserve existing proxy bindings; pass [] to clear bindings and connect directly."`
	Inbounds      []SaveInboundInput `json:"inbounds" jsonschema:"Complete list of inbounds exposed by this node (at least one required)."`
}

type SaveNodeOutput struct {
	Created bool    `json:"created"`
	Node    NodeOut `json:"node"`
}

func (t *Tools) SaveNode(ctx context.Context, _ *mcp.CallToolRequest, in SaveNodeInput) (*mcp.CallToolResult, SaveNodeOutput, error) {
	created := in.ID <= 0

	n := entity.Node{
		ID:            in.ID,
		Name:          strings.TrimSpace(in.Name),
		VPNHost:       strings.TrimSpace(in.VPNHost),
		PanelBaseURL:  strings.TrimSpace(in.PanelBaseURL),
		PanelBasePath: strings.TrimSpace(in.PanelBasePath),
		Token:         strings.TrimSpace(in.Token),
		ProxyIDs:      in.ProxyIDs,
		Inbounds:      make([]entity.Inbound, 0, len(in.Inbounds)),
	}

	for _, ibIn := range in.Inbounds {
		kind := strings.TrimSpace(ibIn.Kind)
		if kind == "" {
			kind = entity.InboundKindVLESS
		}

		ib := entity.Inbound{
			ID:          ibIn.ID,
			Name:        strings.TrimSpace(ibIn.Name),
			Port:        ibIn.Port,
			PublicPort:  ibIn.PublicPort,
			Kind:        kind,
			UDP:         ibIn.UDP,
			VLESS:       vlessFromIn(ibIn.VLESS),
			ImportVLESS: ibIn.ImportVLESS,
			Options:     optionsFromIn(ibIn.Options),
		}

		if ib.Kind == entity.InboundKindHysteria2 {
			if ib.UDP == nil {
				ib.UDP = utils.Ptr(true)
			}

			ib.Hysteria2 = hysteria2FromIn(ibIn.Hysteria2)
		} else if ibIn.Hysteria2 != nil {
			ib.Hysteria2 = hysteria2FromIn(ibIn.Hysteria2)
		}

		n.Inbounds = append(n.Inbounds, ib)
	}

	id, err := t.svc.Save(ctx, n)
	if err != nil {
		return nil, SaveNodeOutput{}, mapNodeError(err)
	}

	saved, err := t.repo.Get(ctx, id)
	if err != nil {
		return nil, SaveNodeOutput{}, fmt.Errorf("nodes.Get saved: %w", err)
	}

	return nil, SaveNodeOutput{
		Created: created,
		Node:    nodeToOut(*saved, nil),
	}, nil
}

// ---- delete_node ------------------------------------------------------------

type DeleteNodeInput struct {
	ID int64 `json:"id" jsonschema:"Numeric node ID to delete."`
}

type DeleteNodeOutput struct {
	Deleted bool  `json:"deleted"`
	ID      int64 `json:"id"`
}

func (t *Tools) DeleteNode(ctx context.Context, _ *mcp.CallToolRequest, in DeleteNodeInput) (*mcp.CallToolResult, DeleteNodeOutput, error) {
	if err := t.svc.Delete(ctx, in.ID); err != nil {
		return nil, DeleteNodeOutput{}, mapNodeError(err)
	}

	return nil, DeleteNodeOutput{Deleted: true, ID: in.ID}, nil
}

// ---- import_node_vless ------------------------------------------------------

type ImportNodeVLESSInput struct {
	NodeID        int64         `json:"node_id,omitempty" jsonschema:"Existing node ID whose stored 3x-ui token may be reused if panel_base_url and panel_base_path match."`
	PanelBaseURL  string        `json:"panel_base_url,omitempty" jsonschema:"3x-ui panel origin URL (optional when node_id is set and URL is unchanged)."`
	PanelBasePath string        `json:"panel_base_path,omitempty" jsonschema:"3x-ui panel base path starting with / (optional when node_id is set and path is unchanged)."`
	Token         string        `json:"token,omitempty" jsonschema:"3x-ui API Bearer token (required when node_id is omitted or URL/base path changed)."`
	Port          int           `json:"port" jsonschema:"Target VLESS inbound port on the 3x-ui panel (1-65535)."`
	ProxyIDs      []int64       `json:"proxy_ids,omitempty" jsonschema:"Optional outbound proxy IDs from subgen_list_proxies to route this import request through. Omit with node_id to reuse the node's saved proxies; pass [] to connect directly."`
	Options       []ProxyOption `json:"options,omitempty" jsonschema:"Existing custom proxy options to merge with panel-managed options."`
}

type ImportNodeVLESSOutput struct {
	VLESS   VlessSettings `json:"vless"`
	Options []ProxyOption `json:"options"`
}

func (t *Tools) ImportNodeVLESS(ctx context.Context, _ *mcp.CallToolRequest, in ImportNodeVLESSInput) (*mcp.CallToolResult, ImportNodeVLESSOutput, error) {
	vless, merged, err := t.svc.ImportVLESS(ctx, entity.VLESSImportRequest{
		NodeID:        in.NodeID,
		PanelBaseURL:  strings.TrimSpace(in.PanelBaseURL),
		PanelBasePath: strings.TrimSpace(in.PanelBasePath),
		Token:         strings.TrimSpace(in.Token),
		Port:          in.Port,
		ProxyIDs:      in.ProxyIDs,
		Options:       optionsFromIn(in.Options),
	})
	if err != nil {
		return nil, ImportNodeVLESSOutput{}, mapNodeError(err)
	}

	outOpts := optionsToOut(merged)
	if outOpts == nil {
		outOpts = []ProxyOption{}
	}

	return nil, ImportNodeVLESSOutput{
		VLESS:   *vlessToOut(vless),
		Options: outOpts,
	}, nil
}

// ---- probe_node -------------------------------------------------------------

type ProbeNodeInput struct {
	ID int64 `json:"id" jsonschema:"Numeric ID of a registered node from subgen_list_nodes."`
}

type RegisteredInboundRef struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"`
}

type PanelInboundProbe struct {
	PanelID            int                    `json:"panel_id"`
	Port               int                    `json:"port"`
	Protocol           string                 `json:"protocol"`
	Remark             string                 `json:"remark"`
	Enable             bool                   `json:"enable"`
	ClientsCount       int                    `json:"clients_count"`
	VLESS              *VlessSettings         `json:"vless,omitempty"`
	Options            []ProxyOption          `json:"options,omitempty"`
	RegisteredInbounds []RegisteredInboundRef `json:"registered_inbounds"`
}

type UnmatchedInboundRef struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Port int    `json:"port"`
}

type ProbeNodeOutput struct {
	NodeID                           int64                 `json:"node_id"`
	NodeName                         string                `json:"node_name"`
	Reachable                        bool                  `json:"reachable"`
	PanelVersion                     string                `json:"panel_version,omitempty"`
	Compatible                       bool                  `json:"compatible"`
	Error                            string                `json:"error,omitempty"`
	PanelInbounds                    []PanelInboundProbe   `json:"panel_inbounds"`
	UnmatchedRegisteredVLESSInbounds []UnmatchedInboundRef `json:"unmatched_registered_vless_inbounds"`
}

func (t *Tools) ProbeNode(ctx context.Context, _ *mcp.CallToolRequest, in ProbeNodeInput) (*mcp.CallToolResult, ProbeNodeOutput, error) {
	node, err := t.repo.Get(ctx, in.ID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || errors.Is(err, entity.ErrNodeNotFound) {
			return nil, ProbeNodeOutput{}, mcpserver.NotFoundError("node not found; call subgen_list_nodes to discover valid node IDs")
		}

		return nil, ProbeNodeOutput{}, fmt.Errorf("nodes.Get: %w", err)
	}

	out := ProbeNodeOutput{
		NodeID:                           node.ID,
		NodeName:                         node.Name,
		PanelInbounds:                    []PanelInboundProbe{},
		UnmatchedRegisteredVLESSInbounds: []UnmatchedInboundRef{},
	}

	target := node.PanelTarget()

	probeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	ver, compatible, err := t.panel.CheckVersion(probeCtx, target)
	if err != nil {
		out.Reachable = false
		out.Error = "panel unreachable or authentication failed"

		return nil, out, nil
	}

	out.Reachable = true
	out.PanelVersion = ver
	out.Compatible = compatible

	if !compatible {
		out.Error = "panel version is below subgen minimum compatibility"
		return nil, out, nil
	}

	rows, err := t.panel.ListInbounds(probeCtx, target)
	if err != nil {
		out.Error = "failed to list panel inbounds"
		return nil, out, nil
	}

	regByPort := make(map[int][]RegisteredInboundRef)
	for _, ib := range node.Inbounds {
		regByPort[ib.Port] = append(regByPort[ib.Port], RegisteredInboundRef{
			ID:   ib.ID,
			Name: ib.Name,
			Kind: ib.Kind,
		})
	}

	panelVLESSPorts := make(map[int]bool)

	for _, row := range rows {
		if row.Protocol == "" || row.Protocol == entity.InboundKindVLESS {
			panelVLESSPorts[row.Port] = true
		}

		regRefs := regByPort[row.Port]
		if regRefs == nil {
			regRefs = []RegisteredInboundRef{}
		}

		probe := PanelInboundProbe{
			PanelID:            row.ID,
			Port:               row.Port,
			Protocol:           row.Protocol,
			Remark:             row.Remark,
			Enable:             row.Enable,
			ClientsCount:       len(row.Clients),
			RegisteredInbounds: regRefs,
		}

		if row.Protocol == entity.InboundKindVLESS {
			stream := row.Stream
			opts := optionsToOut(stream.Options)
			stream.Options = nil
			stream.ManagedOptionKeys = nil

			v := &entity.VLESSSettings{StreamInfo: stream}
			if v.Network == "raw" {
				v.Network = "tcp"
			}

			if v.Security == "" {
				v.Security = "none"
			}

			probe.VLESS = vlessToOut(v)
			probe.Options = opts
		}

		out.PanelInbounds = append(out.PanelInbounds, probe)
	}

	for _, ib := range node.Inbounds {
		if ib.Kind == entity.InboundKindVLESS && !panelVLESSPorts[ib.Port] {
			out.UnmatchedRegisteredVLESSInbounds = append(out.UnmatchedRegisteredVLESSInbounds, UnmatchedInboundRef{
				ID:   ib.ID,
				Name: ib.Name,
				Port: ib.Port,
			})
		}
	}

	sort.Slice(out.UnmatchedRegisteredVLESSInbounds, func(i, j int) bool {
		return out.UnmatchedRegisteredVLESSInbounds[i].Name < out.UnmatchedRegisteredVLESSInbounds[j].Name
	})

	return nil, out, nil
}
