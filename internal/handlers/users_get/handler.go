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
	users  usersRepo
	links  sublinksService
	status substatusService
}

// New builds the handler.
func New(users usersRepo, links sublinksService, status substatusService) *Handler {
	return &Handler{users: users, links: links, status: status}
}

// UsersGet returns stored directory entries and locally generated links.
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

	links, err := h.links.Links(ctx, res.Users)
	if err != nil {
		slog.Error("handler users_get: build subscription links failed", "err", err)
		return nil, err
	}

	counts, err := h.status.ClientCounts(ctx, res.Users)
	if err != nil {
		slog.Error("handler users_get: client counts failed", "err", err)
		return nil, err
	}

	response := &oas.UsersGetOK{Users: make([]oas.UsersGetOKUsersItem, 0, len(res.Users)), Total: res.Total, Page: page, PerPage: perPage}
	for _, u := range res.Users {
		row := oas.UsersGetOKUsersItem{ID: u.ID, Name: u.Name, Inbounds: make([]oas.UsersGetOKUsersItemInboundsItem, 0, len(u.Connections))}
		if u.Description != nil {
			row.Description.SetTo(*u.Description)
		}

		c := counts[u.ID]
		row.Sub.CurrentClients = c.Current
		row.Sub.ObservedClients = c.Observed

		row.Sub.Links = make([]oas.UsersGetOKUsersItemSubLinksItem, 0, len(links[u.ID]))
		for _, link := range links[u.ID] {
			row.Sub.Links = append(row.Sub.Links, oas.UsersGetOKUsersItemSubLinksItem{Title: link.Title, Value: link.Value})
		}

		for _, c := range u.Connections {
			row.Inbounds = append(row.Inbounds, oas.UsersGetOKUsersItemInboundsItem{ID: c.InboundID, Label: c.Name, Port: c.Port})
		}

		response.Users = append(response.Users, row)
	}

	return response, nil
}
