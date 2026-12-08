// Package proxy_password implements the proxyPassword operation
// (POST /admin/api/proxies/password) — returns the stored plaintext password for one
// outbound proxy on explicit admin request (eye toggle).
package proxy_password

import (
	"context"
	"errors"
	"log/slog"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/netproxy"
	"github.com/postlog/subgen/internal/oas"
)

// Handler reveals the stored password for a single outbound proxy.
type Handler struct {
	svc proxiesService
}

// New builds the handler.
func New(svc proxiesService) *Handler { return &Handler{svc: svc} }

// ProxyPassword implements oas.Handler.
func (h *Handler) ProxyPassword(ctx context.Context, req *oas.ProxyPasswordReq) (oas.ProxyPasswordRes, error) {
	p, err := h.svc.Get(ctx, req.ID)
	if err != nil {
		if errors.Is(err, entity.ErrProxyNotFound) {
			return &oas.ProxyPasswordNotFound{ErrMessage: "Proxy not found"}, nil
		}

		slog.Error("handler proxy_password: get failed", "id", req.ID, "err", err)

		return nil, err
	}

	_, _, password := netproxy.SplitURL(p.URL)

	return &oas.ProxyPasswordOK{Password: password}, nil
}
