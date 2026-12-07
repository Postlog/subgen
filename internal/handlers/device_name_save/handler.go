// Package device_name_save handles the DeviceNameSave operation.
package device_name_save

import (
	"context"
	"errors"
	"log/slog"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/oas"
)

const (
	msgInvalidName   = "Enter a device name of 1 to 80 characters"
	msgUnknownDevice = "This device is no longer in the user's records"
)

type Handler struct{ users usersUseCase }

func New(users usersUseCase) *Handler { return &Handler{users: users} }

func (h *Handler) DeviceNameSave(ctx context.Context, req *oas.DeviceNameSaveReq, params oas.DeviceNameSaveParams) (oas.DeviceNameSaveRes, error) {
	err := h.users.SaveDeviceName(ctx, params.ID, entity.DeviceName{HWID: req.Hwid, Name: req.Name})
	switch {
	case err == nil:
		return &oas.MessageResponse{Message: "Device name saved"}, nil
	case errors.Is(err, entity.ErrInvalidDeviceName):
		slog.WarnContext(ctx, "handler device_name_save: invalid name", "id", params.ID)
		return &oas.DeviceNameSaveBadRequest{ErrMessage: msgInvalidName}, nil
	case errors.Is(err, entity.ErrDeviceNotObserved):
		slog.WarnContext(ctx, "handler device_name_save: unknown device", "id", params.ID)
		return &oas.DeviceNameSaveNotFound{ErrMessage: msgUnknownDevice}, nil
	default:
		slog.ErrorContext(ctx, "handler device_name_save: save failed", "id", params.ID, "err", err)
		return nil, err
	}
}
