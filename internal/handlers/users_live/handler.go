// Package users_live serves live observations independently of the stored user directory.
package users_live

import (
	"context"
	"log/slog"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/oas"
)

type Handler struct {
	users usersRepo
	fleet fleetService
}

func New(users usersRepo, fleet fleetService) *Handler { return &Handler{users: users, fleet: fleet} }
func (h *Handler) UsersLive(ctx context.Context, params oas.UsersLiveParams) (oas.UsersLiveRes, error) {
	users, err := h.users.ListByIDs(ctx, params.ID)
	if err != nil {
		slog.Error("handler users_live: read users failed", "err", err)
		return nil, err
	}

	out := &oas.UsersLiveOK{Observations: make([]oas.UsersLiveOKObservationsItem, 0, len(users)), UnreachableNodes: []string{}}
	if len(users) == 0 {
		return out, nil
	}

	fleet, err := h.fleet.PanelFleet(ctx, params.AllowCached.Or(false))
	if err != nil {
		slog.Error("handler users_live: read panels failed", "err", err)
		return nil, err
	}

	out.UnreachableNodes = append(out.UnreachableNodes, fleet.UnreachableNodes...)

	for _, u := range users {
		row := oas.UsersLiveOKObservationsItem{ID: u.ID, MissingInboundIds: []int64{}}

		var observed, unobserved int

		for _, conn := range u.Connections {
			if conn.Kind == entity.InboundKindHysteria2 {
				continue
			}

			if _, ok := fleet.ClientsByInbound[conn.InboundID]; !ok {
				unobserved++
				continue
			}

			observed++

			if fleet.ClientMissing(conn.InboundID, u.Name) {
				row.MissingInboundIds = append(row.MissingInboundIds, conn.InboundID)
			}
		}

		sub := fleet.Sub(u.SubID)
		switch {
		case observed+unobserved == 0:
			row.TrafficStatus = oas.UsersLiveOKObservationsItemTrafficStatusUnmetered
		case observed == 0 || sub == nil:
			row.TrafficStatus = oas.UsersLiveOKObservationsItemTrafficStatusUnavailable
		default:
			row.Stats.SetTo(oas.UsersLiveOKObservationsItemStats{Up: sub.Up, Down: sub.Down})

			row.TrafficStatus = oas.UsersLiveOKObservationsItemTrafficStatusComplete
			if unobserved > 0 {
				row.TrafficStatus = oas.UsersLiveOKObservationsItemTrafficStatusPartial
			}
		}

		out.Observations = append(out.Observations, row)
	}

	return out, nil
}
