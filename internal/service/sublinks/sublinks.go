// Package sublinks builds the per-user list of copyable subscription links shown in the
// admin UI — the raw subscription URL for each engine plus the app deeplinks that embed
// it (clashmi today). The catalog of links lives here, so the admin SPA renders whatever
// the backend declares and hardcodes neither titles nor link formats; adding an engine
// or a deeplink is a one-line catalog change with no frontend edit.
package sublinks

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/mihomo"
	"github.com/postlog/subgen/internal/token"
)

// linkSpec is one entry in the subscription-link catalog: the engine it targets, the
// display title and how to turn the user's resolved sub URL (+ the config's profile
// title) into the copyable value. Keeping the deeplink shape in build() — not as a magic
// string scattered across the code — confines escaping/format to one typed place.
type linkSpec struct {
	title string
	kind  entity.ConfigKind
	build func(subURL, profileTitle string) string
}

// catalog is the ordered set of links offered for every user. Extend it to add an engine
// or an app deeplink; the admin UI needs no change.
var catalog = []linkSpec{
	{title: "Mihomo", kind: entity.ConfigKindMihomo, build: rawURL},
	{title: "Clashmi", kind: entity.ConfigKindMihomo, build: clashmiDeeplink},
}

// rawURL is the identity build: the copyable value is the subscription URL itself.
func rawURL(subURL, _ string) string { return subURL }

// clashmiDeeplink wraps a mihomo subscription URL in clashmi's install-config deeplink.
// name is the config's profile title — what the app labels the imported profile with.
func clashmiDeeplink(subURL, profileTitle string) string {
	return "clashmi://install-config?url=" + url.QueryEscape(subURL) +
		"&name=" + url.QueryEscape(profileTitle) +
		"&overwrite=false&xhwid=true"
}

// Service builds subscription links. It holds the HMAC secret and public base used to
// mint per-user sub URLs and resolves each user's effective profile title via the config
// repositories.
type Service struct {
	secret   string
	base     string
	profiles routingRepo
}

// New builds the service. base is the public base URL (trailing slash trimmed); secret is
// the HMAC secret behind the subscription token.
func New(secret, base string, profiles routingRepo) *Service {
	return &Service{
		secret:   secret,
		base:     strings.TrimRight(base, "/"),
		profiles: profiles,
	}
}

// Links builds the ordered copyable links for each user, keyed by user id. For every
// catalog entry it composes the user's sub URL (base + /sub/<kind>/<token>) and, for
// deeplinks, the effective profile title of that engine's config. Titles are resolved
// per engine — the base once, customs only for users that have one — so a page of users
// is a handful of reads, not one per user.
func (s *Service) Links(ctx context.Context, users []entity.User) (map[int64][]entity.SubLink, error) {
	if len(users) == 0 {
		return map[int64][]entity.SubLink{}, nil
	}

	ids := make([]int64, len(users))
	for i, u := range users {
		ids[i] = u.ID
	}

	titles := make(map[entity.ConfigKind]map[int64]string, len(catalogKinds))
	for _, kind := range catalogKinds {
		byOwner, err := s.profiles.ProfileTitles(ctx, kind, ids)
		if err != nil {
			return nil, fmt.Errorf("profiles.ProfileTitles: %w", err)
		}

		titles[kind] = byOwner
	}

	out := make(map[int64][]entity.SubLink, len(users))

	for i := range users {
		u := &users[i]

		value := token.Make(s.secret, u.SubID)

		links := make([]entity.SubLink, 0, len(catalog))
		for _, spec := range catalog {
			subURL := s.base + "/sub/" + string(spec.kind) + "/" + value
			byOwner := titles[spec.kind]

			title, ok := byOwner[u.ID]
			if !ok {
				title = byOwner[0]
			}

			links = append(links, entity.SubLink{
				Title: spec.title,
				Value: spec.build(subURL, (mihomo.Profile{Title: title}).TitleFor(u.Name)),
			})
		}

		out[u.ID] = links
	}

	return out, nil
}

// catalogKinds is the distinct engine kinds referenced by the catalog, in first-seen
// order. Computed once at package init — the catalog is immutable, so there is no reason
// to recompute it per request.
var catalogKinds = func() []entity.ConfigKind {
	seen := make(map[entity.ConfigKind]struct{}, len(catalog))

	var out []entity.ConfigKind

	for _, spec := range catalog {
		if _, ok := seen[spec.kind]; ok {
			continue
		}

		seen[spec.kind] = struct{}{}
		out = append(out, spec.kind)
	}

	return out
}()
