// Package proxy_save implements the proxySave operation (POST /admin/api/proxies/save) —
// creates or updates an outbound proxy and its target bindings.
package proxy_save

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/oas"
)

// User-facing messages.
const (
	MsgProxyName             = "Proxy name is required (up to 64 characters)"
	MsgProxyURL              = "Proxy URL must use http://, https://, socks5://, or socks5h:// with a valid host and port (port required for SOCKS5)"
	MsgProxyTarget           = "One or more selected panels or mirrored rule-providers no longer exist"
	MsgProxyPasswordRequired = "Changing the proxy address requires re-entering the password (or clearing it)"
	MsgProxyNameTaken        = "A proxy with this name already exists"
	MsgProxyNotFound         = "Proxy not found"
)

// Handler creates or updates an outbound proxy.
type Handler struct {
	svc proxiesService
}

// New builds the handler.
func New(svc proxiesService) *Handler { return &Handler{svc: svc} }

// ProxySave implements oas.Handler.
func (h *Handler) ProxySave(ctx context.Context, req *oas.ProxySaveReq) (oas.ProxySaveRes, error) {
	rps := make([]entity.RuleProviderTarget, 0, len(req.RuleProviders))
	for _, rp := range req.RuleProviders {
		rps = append(rps, entity.RuleProviderTarget{
			ConfigID: rp.ConfigId,
			Name:     strings.TrimSpace(rp.Name),
		})
	}

	id := req.ID.Or(0)
	keepSavedPassword := id > 0 && !req.Password.Set && !req.ClearPassword.Or(false)

	rawURL, err := h.svc.ComposeURLForProxy(ctx, id, req.URL, req.Username.Or(""), req.Password.Or(""), keepSavedPassword)
	if err != nil {
		return h.mapErr(id, req.Name, err)
	}

	p := entity.OutboundProxy{
		ID:            id,
		Name:          strings.TrimSpace(req.Name),
		URL:           rawURL,
		Enabled:       req.Enabled,
		NodeIDs:       req.NodeIds,
		RuleProviders: rps,
	}

	if _, err := h.svc.Save(ctx, p); err != nil {
		return h.mapErr(p.ID, p.Name, err)
	}

	return &oas.MessageResponse{Message: fmt.Sprintf("Proxy saved: %s", p.Name)}, nil
}

func (h *Handler) mapErr(id int64, name string, err error) (oas.ProxySaveRes, error) {
	switch {
	case errors.Is(err, entity.ErrValidationProxyName):
		return &oas.ProxySaveBadRequest{ErrMessage: MsgProxyName}, nil
	case errors.Is(err, entity.ErrValidationProxyURL):
		return &oas.ProxySaveBadRequest{ErrMessage: MsgProxyURL}, nil
	case errors.Is(err, entity.ErrValidationProxyTarget):
		return &oas.ProxySaveBadRequest{ErrMessage: MsgProxyTarget}, nil
	case errors.Is(err, entity.ErrValidationProxyPasswordRequired):
		return &oas.ProxySaveBadRequest{ErrMessage: MsgProxyPasswordRequired}, nil
	case errors.Is(err, entity.ErrProxyNameTaken):
		return &oas.ProxySaveConflict{ErrMessage: MsgProxyNameTaken}, nil
	case errors.Is(err, entity.ErrProxyNotFound):
		return &oas.ProxySaveNotFound{ErrMessage: MsgProxyNotFound}, nil
	default:
		slog.Error("handler proxy_save: save failed", "id", id, "name", name, "err", err)
		return nil, err
	}
}
