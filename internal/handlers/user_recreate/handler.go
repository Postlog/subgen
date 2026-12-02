// Package user_recreate implements the userRecreate operation
// (POST /admin/api/users/recreate).
package user_recreate

import (
	"context"
	"errors"
	"log/slog"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/oas"
)

// MsgRecreated is the success message. Exported so apitest can assert against it without
// duplicating the text.
const MsgRecreated = "Clients recreated"

// Handler re-provisions a user's panel clients from the store.
type Handler struct {
	svc provisioningService
}

// New builds the handler.
func New(svc provisioningService) *Handler { return &Handler{svc: svc} }

// UserRecreate implements oas.Handler. RecreateUser surfaces no domain (4xx) error — a
// missing user or a panel/store failure is an internal condition — so any failure is a
// logged 500.
func (h *Handler) UserRecreate(ctx context.Context, req *oas.UserRecreateReq) (oas.UserRecreateRes, error) {
	if err := h.svc.RecreateUser(ctx, req.ID); err != nil {
		if errors.Is(err, entity.ErrIncompatibleFlows) {
			slog.Warn("handler user_recreate: incompatible client flows", "id", req.ID)
			return &oas.UserRecreateBadRequest{ErrMessage: "All VLESS inbounds assigned to one client on the same panel must use the same flow."}, nil
		}

		slog.Error("handler user_recreate: recreate failed", "id", req.ID, "err", err)

		return nil, err
	}

	return &oas.MessageResponse{Message: MsgRecreated}, nil
}
