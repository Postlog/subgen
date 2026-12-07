// Package device_name_delete handles the DeviceNameDelete operation.
package device_name_delete

import (
	"context"
	"log/slog"

	"github.com/postlog/subgen/internal/oas"
)

type Handler struct{ users usersRepo }

func New(users usersRepo) *Handler { return &Handler{users: users} }

func (h *Handler) DeviceNameDelete(ctx context.Context, req *oas.DeviceNameDeleteReq, params oas.DeviceNameDeleteParams) (oas.DeviceNameDeleteRes, error) {
	if err := h.users.DeleteDeviceName(ctx, params.ID, req.Hwid); err != nil {
		slog.ErrorContext(ctx, "handler device_name_delete: delete failed", "id", params.ID, "err", err)
		return nil, err
	}

	return &oas.MessageResponse{Message: "Device name removed"}, nil
}
