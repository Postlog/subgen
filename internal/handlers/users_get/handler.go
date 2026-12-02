// Package users_get implements the usersGet operation (GET /admin/api/users) — one
// filtered, paged slice of the users table for the admin SPA.
package users_get

import (
	"context"
	"log/slog"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/oas"
)

const (
	defaultPerPage = 50
	maxPerPage     = 200
)

// Handler serves a page of the users list.
type Handler struct {
	users usersRepo
	fleet fleetService
	links sublinksService
}

// New builds the handler.
func New(users usersRepo, fleet fleetService, links sublinksService) *Handler {
	return &Handler{users: users, fleet: fleet, links: links}
}

// UsersGet serves directory and live views. The default combines both for existing clients.
func (h *Handler) UsersGet(ctx context.Context, params oas.UsersGetParams) (oas.UsersGetRes, error) {
	page := params.Page.Or(1)
	if page < 1 {
		page = 1
	}

	perPage := params.PerPage.Or(defaultPerPage)
	if perPage < 1 {
		perPage = defaultPerPage
	}

	if perPage > maxPerPage {
		perPage = maxPerPage
	}

	res, err := h.users.ListPage(ctx, entity.UserListParams{
		NameQuery: params.Q.Or(""), InboundIDs: params.Inbound,
		Limit: perPage, Offset: (page - 1) * perPage,
	})
	if err != nil {
		slog.Error("handler users_get: list page failed", "page", page, "perPage", perPage, "err", err)
		return nil, err
	}

	view := params.View.Or("")
	response := &oas.UsersGetOK{Users: make([]oas.UsersGetOKUsersItem, 0, len(res.Users)), Total: res.Total, Page: page, PerPage: perPage}

	var links map[int64][]entity.SubLink
	if view != oas.UsersGetViewLive {
		links, err = h.links.Links(ctx, res.Users)
		if err != nil {
			slog.Error("handler users_get: build subscription links failed", "err", err)
			return nil, err
		}
	}

	var fl *entity.Fleet
	if view != oas.UsersGetViewDirectory && len(res.Users) > 0 {
		fl, err = h.fleet.PanelFleet(ctx)
		if err != nil {
			slog.Error("handler users_get: read fleet failed", "err", err)
			return nil, err
		}

		response.UnreachableNodes = fl.UnreachableNodes
	}

	for _, u := range res.Users {
		row := oas.UsersGetOKUsersItem{ID: u.ID, Name: u.Name, Inbounds: make([]oas.UsersGetOKUsersItemInboundsItem, 0, len(u.Connections))}
		if view != oas.UsersGetViewLive {
			items := make([]oas.UsersGetOKUsersItemSubLinksItem, 0, len(links[u.ID]))
			for _, link := range links[u.ID] {
				items = append(items, oas.UsersGetOKUsersItemSubLinksItem{Title: link.Title, Value: link.Value})
			}

			row.Sub.SetTo(oas.UsersGetOKUsersItemSub{Links: items})

			if u.Description != nil {
				row.Description.SetTo(*u.Description)
			}
		}

		var observed, unobserved int

		for _, c := range u.Connections {
			in := oas.UsersGetOKUsersItemInboundsItem{ID: c.InboundID, Label: c.Name, Port: c.Port}
			if fl != nil && c.Kind != entity.InboundKindHysteria2 {
				if _, ok := fl.ClientsByInbound[c.InboundID]; ok {
					in.Missing.SetTo(fl.ClientMissing(c.InboundID, u.Name))

					observed++
				} else {
					unobserved++
				}
			}

			if view == "" && !in.Missing.Set {
				in.Missing.SetTo(false)
			}

			row.Inbounds = append(row.Inbounds, in)
		}

		if fl != nil {
			status := oas.UsersGetOKUsersItemTrafficStatusComplete

			switch {
			case observed == 0 && unobserved == 0:
				status = oas.UsersGetOKUsersItemTrafficStatusUnmetered
			case observed == 0:
				status = oas.UsersGetOKUsersItemTrafficStatusUnavailable
			case unobserved > 0:
				status = oas.UsersGetOKUsersItemTrafficStatusPartial
			}

			sub := fl.Sub(u.SubID)
			if observed > 0 && sub == nil {
				status = oas.UsersGetOKUsersItemTrafficStatusUnavailable
			}

			row.TrafficStatus.SetTo(status)

			if (observed > 0 && sub != nil) || view == "" {
				var stats oas.UsersGetOKUsersItemStats
				if sub != nil {
					stats.Up, stats.Down = sub.Up, sub.Down
				}

				row.Stats.SetTo(stats)
			}
		}

		response.Users = append(response.Users, row)
	}

	return response, nil
}
