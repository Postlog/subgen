// Package proxy_delete implements the proxyDelete operation (POST /admin/api/proxies/delete).
package proxy_delete

import (
	"context"
	"errors"
	"log/slog"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/oas"
)

// User-facing messages.
const (
	MsgDeleted  = "Proxy deleted"
	MsgNotFound = "Proxy not found"
)

// Handler deletes an outbound proxy.
type Handler struct {
	svc proxiesService
}

// New builds the handler.
func New(svc proxiesService) *Handler { return &Handler{svc: svc} }

// ProxyDelete implements oas.Handler.
func (h *Handler) ProxyDelete(ctx context.Context, req *oas.ProxyDeleteReq) (oas.ProxyDeleteRes, error) {
	err := h.svc.Delete(ctx, req.ID)
	if err == nil {
		return &oas.MessageResponse{Message: MsgDeleted}, nil
	}

	if errors.Is(err, entity.ErrProxyNotFound) {
		slog.Warn("handler proxy_delete: proxy not found", "id", req.ID)
		return &oas.ProxyDeleteNotFound{ErrMessage: MsgNotFound}, nil
	}

	slog.Error("handler proxy_delete: delete failed", "id", req.ID, "err", err)

	return nil, err
}
