package sub

import (
	"context"
	"fmt"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/mihomo/render"
)

// MihomoRenderer is the mihomo (Clash.Meta) engineRenderer: it loads the config's
// mihomo content (scoped by config id) and renders the per-subscriber YAML profile.
type MihomoRenderer struct {
	routing    routingRepo
	publicBase string
}

// NewMihomoRenderer builds the mihomo renderer. publicBase rewrites mirrored
// rule-provider URLs; the response metadata (filename, title, update interval) is read
// per-config from the store at render time.
func NewMihomoRenderer(routing routingRepo, publicBase string) *MihomoRenderer {
	return &MihomoRenderer{routing: routing, publicBase: publicBase}
}

// Kind reports the engine this renderer serves.
func (m *MihomoRenderer) Kind() entity.ConfigKind { return entity.ConfigKindMihomo }

// Render builds the subscriber YAML and response metadata from the same saved revision.
// The title and filename combine the stored prefixes with the Subgen username.
func (m *MihomoRenderer) Render(ctx context.Context, sub *entity.Subscriber, userID int64, username, token string) ([]byte, RenderMeta, error) {
	stored, version, err := m.routing.SubscriptionProfile(ctx, userID)
	if err != nil {
		return nil, RenderMeta{}, fmt.Errorf("routing.SubscriptionProfile: %w", err)
	}

	profile := stored.Profile
	title := profile.TitleFor(username)
	filename := profile.FilenameFor(username)

	prepared, err := render.Prepare(render.OptionsFromProfile(version.ID, stored, m.publicBase))
	if err != nil {
		return nil, RenderMeta{}, fmt.Errorf("render.Prepare: %w", err)
	}

	body, digest, err := prepared.RenderWithDigest(sub, token, title, filename, profile.UpdateInterval)
	if err != nil {
		return nil, RenderMeta{}, fmt.Errorf("prepared.RenderWithDigest: %w", err)
	}

	meta := RenderMeta{
		Version:        version,
		Digest:         digest[:],
		ContentType:    "text/yaml; charset=utf-8",
		Filename:       filename,
		ProfileTitle:   title,
		UpdateInterval: profile.UpdateInterval,
	}

	return body, meta, nil
}

// RenderRuleProvider builds the classical-text body served at /sub/mihomo/{token}/rules/{name}:
// the named authored rule-provider's matcher list from the user's effective config.
// External providers are not served here.
func (m *MihomoRenderer) RenderRuleProvider(ctx context.Context, userID int64, name string) ([]byte, bool, error) {
	matchers, found, err := m.routing.AuthoredRuleProviderMatchers(ctx, userID, name)
	if err != nil {
		return nil, false, fmt.Errorf("routing.AuthoredRuleProviderMatchers: %w", err)
	}

	if !found {
		return nil, false, nil
	}

	return render.RenderAuthoredProvider(matchers), true, nil
}

// RenderProxies builds the proxy-provider YAML document served at /sub/mihomo/{token}/proxies:
// all proxies assigned to the subscriber with config-scoped inbound aliases applied.
func (m *MihomoRenderer) RenderProxies(ctx context.Context, userID int64, loadSub func() (*entity.Subscriber, error)) ([]byte, error) {
	aliases, err := m.routing.EffectiveInboundAliases(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("routing.EffectiveInboundAliases: %w", err)
	}

	sub, err := loadSub()
	if err != nil {
		return nil, err
	}

	return render.RenderAllProxies(sub, aliases)
}

// RenderGroupProxies builds the proxy-provider YAML document served at
// /sub/mihomo/{token}/proxies/groups/{name}: the inbound members of the named group in
// exact saved order, with member and config-scoped inbound aliases applied.
// Checks group existence before calling loadSub so stale URLs avoid fleet work.
func (m *MihomoRenderer) RenderGroupProxies(ctx context.Context, userID int64, name string, loadSub func() (*entity.Subscriber, error)) ([]byte, bool, error) {
	group, aliases, found, err := m.routing.GroupForProxies(ctx, userID, name)
	if err != nil {
		return nil, false, fmt.Errorf("routing.GroupForProxies: %w", err)
	}

	if !found {
		return nil, false, nil
	}

	sub, err := loadSub()
	if err != nil {
		return nil, false, err
	}

	return render.RenderGroupProxies(sub, group, aliases)
}

// RenderInboundProxy builds the proxy-provider YAML document served at
// /sub/mihomo/{token}/proxies/inbounds/{id}: a single inbound referenced directly by a
// top-level routing rule in the user's effective config.
// Checks reference existence before calling loadSub so stale URLs avoid fleet work.
func (m *MihomoRenderer) RenderInboundProxy(ctx context.Context, userID, inboundID int64, loadSub func() (*entity.Subscriber, error)) ([]byte, bool, error) {
	alias, found, err := m.routing.InboundProxyAlias(ctx, userID, inboundID)
	if err != nil {
		return nil, false, fmt.Errorf("routing.InboundProxyAlias: %w", err)
	}

	if !found {
		return nil, false, nil
	}

	sub, err := loadSub()
	if err != nil {
		return nil, false, err
	}

	var aliases map[int64]string
	if alias != "" {
		aliases = map[int64]string{inboundID: alias}
	}

	body, err := render.RenderInboundProxy(sub, inboundID, aliases)

	return body, true, err
}
