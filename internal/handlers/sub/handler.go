// Package sub handles GET /sub/{kind}/{token} — the per-client subscription. The
// engine (kind) is a path segment so one token serves whatever format the client app
// needs; rendering is delegated to a per-kind engineRenderer (mihomo today).
package sub

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/oas"
)

// RenderMeta is the engine-specific response metadata for a rendered subscription.
// The profile fields are per-config (read from the store by the engine renderer, with
// defaults already applied), not service-wide config.
type RenderMeta struct {
	Version        entity.ConfigVersion
	Digest         []byte // SHA-256 of rendered body and profile headers
	ContentType    string // e.g. "text/yaml; charset=utf-8"
	Filename       string // Content-Disposition filename
	ProfileTitle   string // Profile-Title header (plain text; base64-wrapped here)
	UpdateInterval int    // Profile-Update-Interval, hours
}

// Handler resolves the subscription owner and records the revision returned by the renderer.
type Handler struct {
	users     usersRepo
	fleet     fleetService
	renderers map[entity.ConfigKind]EngineRenderer
}

// New builds the handler. renderers maps each supported engine kind to its renderer.
func New(users usersRepo, fleet fleetService, renderers map[entity.ConfigKind]EngineRenderer) *Handler {
	return &Handler{
		users: users, fleet: fleet, renderers: renderers,
	}
}

// Sub implements oas.Handler. An unknown engine kind or an unmatched token is a 404
// (SubNotFound); a matched token renders the subscriber's profile with the engine's
// headers. Store/render failures bubble up as 5xx via the central ErrorHandler.
//
// Note: ogen pins the 200 media type from the spec (application/yaml), so RenderMeta's
// content type is not echoed per-request — every engine here serves YAML.
func (h *Handler) Sub(ctx context.Context, params oas.SubParams) (oas.SubRes, error) {
	kind := entity.ConfigKind(params.Kind)

	renderer, ok := h.renderers[kind]
	if !ok || params.Token == "" {
		return &oas.SubNotFound{Data: strings.NewReader("not found\n")}, nil
	}

	// Resolve the token against service-owned users only — clients created
	// directly on a panel are not served.
	user, err := h.users.BySubscriptionToken(ctx, params.Token)
	if err != nil {
		return nil, fmt.Errorf("users.BySubscriptionToken: %w", err)
	}

	if user == nil {
		return &oas.SubNotFound{Data: strings.NewReader("not found\n")}, nil
	}

	// Stamp fetch start before reading bindings/profile so a slower earlier request
	// cannot overwrite a newer delivery recorded by an overlapping refresh.
	fetchedAt := time.Now().UnixMilli()

	sub, hasUsage, err := h.fleet.Subscriber(ctx, *user)
	if err != nil {
		return nil, fmt.Errorf("fleet.Subscriber: %w", err)
	}

	var usage oas.OptString
	if hasUsage {
		usage = oas.NewOptString(userinfo(sub.Up, sub.Down, sub.Total, sub.Expiry))
	}

	body, meta, err := renderer.Render(ctx, sub, user.ID, user.Name)
	if err != nil {
		return nil, fmt.Errorf("renderer.Render: %w", err)
	}

	client := entity.SubscriptionClient{
		UserAgent:       strings.TrimSpace(params.UserAgent.Or("")),
		HWID:            strings.TrimSpace(params.XHWID.Or("")),
		Version:         meta.Version,
		DeliveredDigest: meta.Digest,
		FetchedAt:       fetchedAt,
	}
	if err := h.users.RecordSubscriptionClient(ctx, user.ID, kind, client); err != nil {
		slog.WarnContext(ctx, "handler sub: recording subscription client failed", "userID", user.ID, "err", err)
	}

	return &oas.SubOKHeaders{
		ProfileUpdateInterval: oas.NewOptString(fmt.Sprintf("%d", meta.UpdateInterval)),
		ProfileTitle:          oas.NewOptString("base64:" + base64.StdEncoding.EncodeToString([]byte(meta.ProfileTitle))),
		ContentDisposition:    oas.NewOptString(fmt.Sprintf("attachment; filename=%q", meta.Filename)),
		SubscriptionUserinfo:  usage,
		Response:              oas.SubOK{Data: bytes.NewReader(body)},
	}, nil
}

// userinfo formats the Subscription-Userinfo header. Expiry is ms epoch; we emit
// seconds. expire is omitted when 0 (no expiry) so clients don't render "1970".
func userinfo(up, down, total, expiryMs int64) string {
	s := fmt.Sprintf("upload=%d; download=%d; total=%d", up, down, total)
	if expiryMs > 0 {
		s += fmt.Sprintf("; expire=%d", expiryMs/1000)
	}

	return s
}
