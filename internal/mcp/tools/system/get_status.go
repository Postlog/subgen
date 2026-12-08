// Package system registers system-level MCP tools (get_status).
package system

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/postlog/subgen/internal/entity"
	mcpserver "github.com/postlog/subgen/internal/mcp/server"
	"github.com/postlog/subgen/internal/utils"
)

// Tools groups system diagnostics MCP handlers.
type Tools struct {
	status         statusRepo
	publicBase     string
	tlsEnabled     bool
	supportedKinds []string
}

// New constructs the system MCP toolset with primitive bootstrap fields and the status repo.
func New(status statusRepo, publicBase string, tlsEnabled bool, supportedKinds []string) *Tools {
	kinds := make([]string, len(supportedKinds))
	copy(kinds, supportedKinds)

	return &Tools{
		status:         status,
		publicBase:     publicBase,
		tlsEnabled:     tlsEnabled,
		supportedKinds: kinds,
	}
}

// Register adds all system tools to the MCP server.
func (t *Tools) Register(s *mcp.Server) {
	mcpserver.AddScopedTool(
		s,
		&mcp.Tool{
			Name:        "subgen_get_status",
			Description: "Return subgen health status, configuration metadata, entity counts, revisions, and latest migration.",
			Annotations: &mcp.ToolAnnotations{
				Title:           "Get service status",
				ReadOnlyHint:    true,
				DestructiveHint: utils.Ptr(false),
				IdempotentHint:  true,
				OpenWorldHint:   utils.Ptr(false),
			},
		},
		entity.MCPScopeRead,
		t.GetStatus,
	)
}

// GetStatusInput is the empty input for get_status.
type GetStatusInput struct{}

// StatusCounts holds aggregate SQLite row counts.
type StatusCounts struct {
	Nodes             int `json:"nodes"`
	Inbounds          int `json:"inbounds"`
	Users             int `json:"users"`
	CustomConfigs     int `json:"custom_configs"`
	MirroredProviders int `json:"mirrored_providers"`
}

// GetStatusOutput is the structured response returned by get_status.
type GetStatusOutput struct {
	Status                string       `json:"status"`
	PublicBase            string       `json:"public_base"`
	TLSEnabled            bool         `json:"tls_enabled"`
	SupportedKinds        []string     `json:"supported_kinds"`
	Counts                StatusCounts `json:"counts"`
	MirrorCatalogRevision int64        `json:"mirror_catalog_revision"`
	BaseMihomoRevision    int64        `json:"base_mihomo_revision"`
	LastMigration         string       `json:"last_migration"`
}

// GetStatus implements the get_status MCP tool.
func (t *Tools) GetStatus(ctx context.Context, _ *mcp.CallToolRequest, _ GetStatusInput) (*mcp.CallToolResult, GetStatusOutput, error) {
	sum, err := t.status.Summary(ctx)
	if err != nil {
		return nil, GetStatusOutput{}, fmt.Errorf("status.Summary: %w", err)
	}

	kinds := make([]string, len(t.supportedKinds))
	copy(kinds, t.supportedKinds)

	return nil, GetStatusOutput{
		Status:         "ok",
		PublicBase:     t.publicBase,
		TLSEnabled:     t.tlsEnabled,
		SupportedKinds: kinds,
		Counts: StatusCounts{
			Nodes:             sum.NodesCount,
			Inbounds:          sum.InboundsCount,
			Users:             sum.UsersCount,
			CustomConfigs:     sum.CustomConfigsCount,
			MirroredProviders: sum.MirroredProviders,
		},
		MirrorCatalogRevision: sum.MirrorCatalogRevision,
		BaseMihomoRevision:    sum.BaseMihomoRevision,
		LastMigration:         sum.LastMigration,
	}, nil
}
