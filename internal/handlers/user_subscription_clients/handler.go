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

type Handler struct{ status substatusService }

func New(status substatusService) *Handler { return &Handler{status: status} }

func (h *Handler) UserSubscriptionClients(ctx context.Context, params oas.UserSubscriptionClientsParams) (oas.UserSubscriptionClientsRes, error) {
	target, clients, err := h.status.UserClients(ctx, params.ID)
	if errors.Is(err, entity.ErrUserNotFound) {
		slog.WarnContext(ctx, "handler user_subscription_clients: unknown user", "id", params.ID)
		return &oas.UserSubscriptionClientsNotFound{ErrMessage: msgUserNotFound}, nil
	}

	if err != nil {
		slog.ErrorContext(ctx, "handler user_subscription_clients: read failed", "id", params.ID, "err", err)
		return nil, err
	}

	response := &oas.UserSubscriptionClientsOK{Revision: target.Revision, Personal: target.Personal, Clients: make([]oas.UserSubscriptionClientsOKClientsItem, 0, len(clients))}
	for _, client := range clients {
		var name oas.OptString
		if client.DeviceName != "" {
			name.SetTo(client.DeviceName)
		}

		var contentChanged oas.OptBool
		if client.ContentChanged {
			contentChanged.SetTo(true)
		}

		label, platform := agentLabel(client.UserAgent)
		response.Clients = append(response.Clients, oas.UserSubscriptionClientsOKClientsItem{
			Revision:       client.Version.Revision,
			Personal:       client.Version.Personal,
			Current:        client.Current,
			ContentChanged: contentChanged,
			FetchedAt:      client.FetchedAt,
			UserAgent:      client.UserAgent,
			Label:          label,
			Platform:       platform,
			DeviceName:     name,
			Hwid:           client.HWID,
		})
	}

	return response, nil
}
