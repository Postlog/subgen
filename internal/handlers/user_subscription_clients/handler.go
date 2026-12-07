// Package user_subscription_clients serves subscription fetch history in the user editor.
package user_subscription_clients

import (
	"context"
	"errors"
	"log/slog"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/oas"
)

const msgUserNotFound = "User not found"

type Handler struct{ users usersRepo }

func New(users usersRepo) *Handler { return &Handler{users: users} }

func (h *Handler) UserSubscriptionClients(ctx context.Context, params oas.UserSubscriptionClientsParams) (oas.UserSubscriptionClientsRes, error) {
	clients, err := h.users.SubscriptionClients(ctx, params.ID)
	if errors.Is(err, entity.ErrUserNotFound) {
		slog.WarnContext(ctx, "handler user_subscription_clients: unknown user", "id", params.ID)
		return &oas.UserSubscriptionClientsNotFound{ErrMessage: msgUserNotFound}, nil
	}

	if err != nil {
		slog.ErrorContext(ctx, "handler user_subscription_clients: read failed", "id", params.ID, "err", err)
		return nil, err
	}

	response := &oas.UserSubscriptionClientsOK{Clients: make([]oas.UserSubscriptionClientsOKClientsItem, 0, len(clients))}
	for _, client := range clients {
		response.Clients = append(response.Clients, oas.UserSubscriptionClientsOKClientsItem{
			UserAgent: client.UserAgent, Label: agentLabel(client.UserAgent), Hwid: client.HWID,
		})
	}

	return response, nil
}
