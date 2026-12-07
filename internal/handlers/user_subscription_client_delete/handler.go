// Package user_subscription_client_delete implements the userSubscriptionClientDelete operation.
package user_subscription_client_delete

import (
	"context"
	"log/slog"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/oas"
)

type Handler struct{ users usersRepo }

func New(users usersRepo) *Handler { return &Handler{users: users} }

func (h *Handler) UserSubscriptionClientDelete(ctx context.Context, req *oas.UserSubscriptionClientDeleteReq, params oas.UserSubscriptionClientDeleteParams) (oas.UserSubscriptionClientDeleteRes, error) {
	if err := h.users.DeleteSubscriptionClient(ctx, params.ID, entity.ConfigKindMihomo, req.UserAgent, req.Hwid); err != nil {
		slog.ErrorContext(ctx, "handler user_subscription_client_delete: delete failed", "id", params.ID, "err", err)
		return nil, err
	}

	return &oas.MessageResponse{Message: "Client record deleted"}, nil
}
