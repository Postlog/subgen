// Package mcp_sessions_get implements the mcpSessionsGet operation
// (GET /admin/api/mcp/sessions) — list active MCP OAuth 2.1 sessions.
package mcp_sessions_get

import (
	"context"
	"log/slog"

	"github.com/postlog/subgen/internal/oas"
)

// Handler lists active MCP OAuth sessions for the admin API.
type Handler struct {
	oauth oauthService
}

// New builds the handler.
func New(oauth oauthService) *Handler { return &Handler{oauth: oauth} }

// McpSessionsGet implements oas.Handler.
func (h *Handler) McpSessionsGet(ctx context.Context) (oas.McpSessionsGetRes, error) {
	sessions, err := h.oauth.ListSessions(ctx)
	if err != nil {
		slog.Error("handler mcp_sessions_get: list failed", "err", err)
		return nil, err
	}

	out := make([]oas.McpSessionsGetOKSessionsItem, 0, len(sessions))
	for _, s := range sessions {
		out = append(out, oas.McpSessionsGetOKSessionsItem{
			FamilyId:        s.FamilyID,
			ClientId:        s.ClientID,
			ClientName:      s.ClientName,
			Scope:           s.Scope,
			CreatedAt:       s.CreatedAt,
			ExpiresAt:       s.ExpiresAt,
			FamilyExpiresAt: s.FamilyExpiresAt,
		})
	}

	return &oas.McpSessionsGetOK{Sessions: out}, nil
}
