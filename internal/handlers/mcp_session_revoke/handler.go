// Package mcp_session_revoke implements the mcpSessionRevoke operation
// (POST /admin/api/mcp/sessions/revoke) — revoke one MCP OAuth session family or all sessions.
package mcp_session_revoke

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/oas"
)

const (
	msgInvalidTarget  = "Specify either familyId or all=true"
	msgSessionMissing = "MCP OAuth session not found"
)

// Handler revokes active MCP OAuth sessions.
type Handler struct {
	oauth oauthService
}

// New builds the handler.
func New(oauth oauthService) *Handler { return &Handler{oauth: oauth} }

// McpSessionRevoke implements oas.Handler.
func (h *Handler) McpSessionRevoke(ctx context.Context, req *oas.McpSessionRevokeReq) (oas.McpSessionRevokeRes, error) {
	all := req.All.Or(false)
	familyID := strings.TrimSpace(req.FamilyId.Or(""))

	if (all && familyID != "") || (!all && familyID == "") {
		slog.Warn("handler mcp_session_revoke: invalid request")
		return &oas.McpSessionRevokeBadRequest{ErrMessage: msgInvalidTarget}, nil
	}

	if all {
		count, err := h.oauth.RevokeAllSessions(ctx)
		if err != nil {
			slog.Error("handler mcp_session_revoke: revoke all failed", "err", err)
			return nil, err
		}

		slog.Info("handler mcp_session_revoke: revoked all sessions", "tokens_revoked", count)

		return &oas.MessageResponse{Message: "All MCP OAuth sessions revoked"}, nil
	}

	if err := h.oauth.RevokeSession(ctx, familyID); err != nil {
		if errors.Is(err, entity.ErrOAuthSessionNotFound) {
			slog.Warn("handler mcp_session_revoke: session missing", "family_id", familyID)
			return &oas.McpSessionRevokeNotFound{ErrMessage: msgSessionMissing}, nil
		}

		slog.Error("handler mcp_session_revoke: revoke failed", "family_id", familyID, "err", err)

		return nil, err
	}

	slog.Info("handler mcp_session_revoke: revoked session", "family_id", familyID)

	return &oas.MessageResponse{Message: "MCP OAuth session revoked"}, nil
}
