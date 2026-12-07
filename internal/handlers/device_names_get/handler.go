// Package device_names_get handles the DeviceNamesGet operation.
package device_names_get

import (
	"context"
	"log/slog"

	"github.com/postlog/subgen/internal/oas"
)

type Handler struct{ users usersRepo }

func New(users usersRepo) *Handler { return &Handler{users: users} }

func (h *Handler) DeviceNamesGet(ctx context.Context, params oas.DeviceNamesGetParams) (oas.DeviceNamesGetRes, error) {
	devices, more, err := h.users.ListDeviceNames(ctx, params.ID, params.Page.Or(1))
	if err != nil {
		slog.ErrorContext(ctx, "handler device_names_get: read failed", "id", params.ID, "err", err)
		return nil, err
	}

	out := &oas.DeviceNamesGetOK{Devices: make([]oas.DeviceNamesGetOKDevicesItem, 0, len(devices)), HasMore: more}
	for _, device := range devices {
		out.Devices = append(out.Devices, oas.DeviceNamesGetOKDevicesItem{Hwid: device.HWID, Name: device.Name})
	}

	return out, nil
}
