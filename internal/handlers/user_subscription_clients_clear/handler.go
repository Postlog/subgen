// Package user_subscription_clients_clear implements the userSubscriptionClientsClear operation.
package user_subscription_clients_clear

import (
	"context"
	"log/slog"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/oas"
)

type Handler struct{ users usersRepo }

func New(users usersRepo) *Handler { return &Handler{users: users} }

func (h *Handler) UserSubscriptionClientsClear(ctx context.Context, params oas.UserSubscriptionClientsClearParams) (oas.UserSubscriptionClientsClearRes, error) {
	if err := h.users.ClearSubscriptionClients(ctx, params.ID, entity.ConfigKindMihomo); err != nil {
		slog.ErrorContext(ctx, "handler user_subscription_clients_clear: delete failed", "id", params.ID, "err", err)
		return nil, err
	}

	return &oas.MessageResponse{Message: "Client records cleared"}, nil
}
