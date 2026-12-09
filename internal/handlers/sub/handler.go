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
	"github.com/postlog/subgen/internal/useragent"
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
	renderer, user, kind, ok, err := h.resolveUser(ctx, params.Kind, params.Token)
	if err != nil {
		slog.ErrorContext(ctx, "handler sub: resolve user failed", "kind", params.Kind, "err", err)
		return nil, err
	}

	if !ok {
		return &oas.SubNotFound{Data: strings.NewReader("not found\n")}, nil
	}

	// Stamp fetch start before reading bindings/profile so a slower earlier request
	// cannot overwrite a newer delivery recorded by an overlapping refresh.
	fetchedAt := time.Now().UnixMilli()

	sub, hasUsage, err := h.fleet.Subscriber(ctx, *user)
	if err != nil {
		slog.ErrorContext(ctx, "handler sub: load subscriber failed", "userID", user.ID, "err", err)
		return nil, fmt.Errorf("fleet.Subscriber: %w", err)
	}

	var usage oas.OptString
	if hasUsage {
		usage = oas.NewOptString(userinfo(sub.Up, sub.Down, sub.Total, sub.Expiry))
	}

	body, meta, err := renderer.Render(ctx, sub, user.ID, user.Name, params.Token)
	if err != nil {
		slog.ErrorContext(ctx, "handler sub: render failed", "userID", user.ID, "kind", kind, "err", err)
		return nil, fmt.Errorf("renderer.Render: %w", err)
	}

	client := entity.SubscriptionClient{
		UserAgent:       useragent.SanitizeHeader(params.UserAgent.Or(""), useragent.MaxUserAgentBytes),
		HWID:            useragent.SanitizeHeader(params.XHWID.Or(""), useragent.MaxHWIDBytes),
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

// SubRules implements oas.Handler: GET /sub/{kind}/{token}/rules/{name} — an authored
// rule-provider's classical-text matcher list. Resolves the user and effective config
// directly from SQLite without touching the fleet or panels.
func (h *Handler) SubRules(ctx context.Context, params oas.SubRulesParams) (oas.SubRulesRes, error) {
	renderer, user, _, ok, err := h.resolveUser(ctx, params.Kind, params.Token)
	if err != nil {
		slog.ErrorContext(ctx, "handler sub_rules: resolve user failed", "kind", params.Kind, "provider", params.Name, "err", err)
		return nil, err
	}

	if !ok {
		return &oas.SubRulesNotFound{Data: strings.NewReader("not found\n")}, nil
	}

	body, found, err := renderer.RenderRuleProvider(ctx, user.ID, params.Name)
	if err != nil {
		slog.ErrorContext(ctx, "handler sub_rules: render provider failed", "userID", user.ID, "provider", params.Name, "err", err)
		return nil, fmt.Errorf("renderer.RenderRuleProvider: %w", err)
	}

	if !found {
		return &oas.SubRulesNotFound{Data: strings.NewReader("not found\n")}, nil
	}

	return &oas.SubRulesOKHeaders{
		XContentTypeOptions: oas.NewOptString("nosniff"),
		Response:            oas.SubRulesOK{Data: bytes.NewReader(body)},
	}, nil
}

// SubProxies implements oas.Handler: GET /sub/{kind}/{token}/proxies — all proxies
// assigned to the subscriber, served as a live proxy-provider YAML document.
func (h *Handler) SubProxies(ctx context.Context, params oas.SubProxiesParams) (oas.SubProxiesRes, error) {
	body, found, err := h.renderLiveProxies(ctx, "sub_proxies", params.Kind, params.Token, func(r EngineRenderer, userID int64, loadSub func() (*entity.Subscriber, error)) ([]byte, bool, error) {
		b, err := r.RenderProxies(ctx, userID, loadSub)
		return b, true, err
	})
	if err != nil {
		return nil, err
	}

	if !found {
		return &oas.SubProxiesNotFound{Data: strings.NewReader("not found\n")}, nil
	}

	return &oas.SubProxiesOKHeaders{
		XContentTypeOptions: oas.NewOptString("nosniff"),
		Response:            oas.SubProxiesOK{Data: bytes.NewReader(body)},
	}, nil
}

// SubGroupProxies implements oas.Handler: GET /sub/{kind}/{token}/proxies/groups/{name} —
// the inbound proxies belonging to a specific proxy-group in exact operator order.
func (h *Handler) SubGroupProxies(ctx context.Context, params oas.SubGroupProxiesParams) (oas.SubGroupProxiesRes, error) {
	body, found, err := h.renderLiveProxies(ctx, "sub_group_proxies", params.Kind, params.Token, func(r EngineRenderer, userID int64, loadSub func() (*entity.Subscriber, error)) ([]byte, bool, error) {
		return r.RenderGroupProxies(ctx, userID, params.Name, loadSub)
	})
	if err != nil {
		return nil, err
	}

	if !found {
		return &oas.SubGroupProxiesNotFound{Data: strings.NewReader("not found\n")}, nil
	}

	return &oas.SubGroupProxiesOKHeaders{
		XContentTypeOptions: oas.NewOptString("nosniff"),
		Response:            oas.SubGroupProxiesOK{Data: bytes.NewReader(body)},
	}, nil
}

// SubInboundProxies implements oas.Handler: GET /sub/{kind}/{token}/proxies/inbounds/{id} —
// a single inbound proxy referenced by a direct routing rule or a wrapped ordered
// select/fallback/relay group.
func (h *Handler) SubInboundProxies(ctx context.Context, params oas.SubInboundProxiesParams) (oas.SubInboundProxiesRes, error) {
	body, found, err := h.renderLiveProxies(ctx, "sub_inbound_proxies", params.Kind, params.Token, func(r EngineRenderer, userID int64, loadSub func() (*entity.Subscriber, error)) ([]byte, bool, error) {
		return r.RenderInboundProxy(ctx, userID, params.ID, loadSub)
	})
	if err != nil {
		return nil, err
	}

	if !found {
		return &oas.SubInboundProxiesNotFound{Data: strings.NewReader("not found\n")}, nil
	}

	return &oas.SubInboundProxiesOKHeaders{
		XContentTypeOptions: oas.NewOptString("nosniff"),
		Response:            oas.SubInboundProxiesOK{Data: bytes.NewReader(body)},
	}, nil
}

// renderLiveProxies shares user resolution, lazy subscriber loading, and 5xx logging
// across the three live proxy-provider endpoints.
func (h *Handler) renderLiveProxies(
	ctx context.Context,
	op, kindStr, tokenStr string,
	renderFn func(r EngineRenderer, userID int64, loadSub func() (*entity.Subscriber, error)) ([]byte, bool, error),
) ([]byte, bool, error) {
	renderer, user, _, ok, err := h.resolveUser(ctx, kindStr, tokenStr)
	if err != nil {
		slog.ErrorContext(ctx, "handler "+op+": resolve user failed", "kind", kindStr, "err", err)
		return nil, false, err
	}

	if !ok {
		return nil, false, nil
	}

	loadSub := func() (*entity.Subscriber, error) {
		sub, _, err := h.fleet.Subscriber(ctx, *user)
		if err != nil {
			return nil, fmt.Errorf("fleet.Subscriber: %w", err)
		}

		return sub, nil
	}

	body, found, err := renderFn(renderer, user.ID, loadSub)
	if err != nil {
		slog.ErrorContext(ctx, "handler "+op+": render failed", "userID", user.ID, "err", err)
		return nil, false, err
	}

	return body, found, nil
}

// resolveUser validates the engine kind and resolves the indexed subscription token to a
// service-owned user.
func (h *Handler) resolveUser(ctx context.Context, kindStr, tokenStr string) (EngineRenderer, *entity.User, entity.ConfigKind, bool, error) {
	kind := entity.ConfigKind(kindStr)

	renderer, ok := h.renderers[kind]
	if !ok || tokenStr == "" {
		return nil, nil, "", false, nil
	}

	// Resolve the token against service-owned users only — clients created
	// directly on a panel are not served.
	user, err := h.users.BySubscriptionToken(ctx, tokenStr)
	if err != nil {
		return nil, nil, "", false, fmt.Errorf("users.BySubscriptionToken: %w", err)
	}

	if user == nil {
		return nil, nil, "", false, nil
	}

	return renderer, user, kind, true, nil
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
