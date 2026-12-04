// Package config_access exposes the base audience's current inbound assignments.
package config_access

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/oas"
)

type Handler struct {
	users        usersRepo
	provisioning provisioningService
}

func New(users usersRepo, provisioning provisioningService) *Handler {
	return &Handler{users: users, provisioning: provisioning}
}

func (h *Handler) ConfigAccess(ctx context.Context) (oas.ConfigAccessRes, error) {
	c, err := h.users.ProfileCoverage(ctx, entity.ConfigKindMihomo)
	if err != nil {
		slog.ErrorContext(ctx, "read base profile coverage", "err", err)
		return nil, err
	}

	out := &oas.ConfigAccessOK{Total: c.Total, Inbounds: make([]oas.ConfigAccessOKInboundsItem, 0, len(c.Assigned))}
	for _, id := range slices.Sorted(maps.Keys(c.Assigned)) {
		out.Inbounds = append(out.Inbounds, oas.ConfigAccessOKInboundsItem{InboundId: id, Assigned: c.Assigned[id]})
	}

	return out, nil
}

func (h *Handler) GrantConfigAccess(ctx context.Context, req *oas.GrantConfigAccessReq) (oas.GrantConfigAccessRes, error) {
	b, err := h.provisioning.GrantProfileInbound(ctx, req.InboundId, req.After.Or(0))
	if errors.Is(err, entity.ErrInboundNotFound) || errors.Is(err, entity.ErrVLESSInbound) {
		return &oas.GrantConfigAccessBadRequest{ErrMessage: "Inbound was not found in the catalog or on its panel."}, nil
	}

	if err != nil {
		slog.ErrorContext(ctx, "grant base profile access", "inboundID", req.InboundId, "err", err)
		return nil, err
	}

	return &oas.GrantConfigAccessOK{Granted: b.Granted, Failed: append([]string{}, b.Failed...), Next: b.Next}, nil
}
