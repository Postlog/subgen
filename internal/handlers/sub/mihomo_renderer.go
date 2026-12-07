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
func (m *MihomoRenderer) Render(ctx context.Context, sub *entity.Subscriber, userID int64, username string) ([]byte, RenderMeta, error) {
	stored, version, err := m.routing.SubscriptionProfile(ctx, userID)
	if err != nil {
		return nil, RenderMeta{}, fmt.Errorf("routing.SubscriptionProfile: %w", err)
	}

	profile := stored.Profile
	opts := render.Options{
		ConfigID:            version.ID,
		InboundAliases:      stored.InboundAliases,
		BaseYAML:            stored.BaseYAML,
		Rules:               stored.Rules,
		Groups:              stored.Groups,
		Providers:           stored.Providers,
		HideGlobal:          profile.HideGlobal,
		BlockUnsupportedUDP: profile.BlockUnsupportedUDP,
		PublicBase:          m.publicBase,
	}

	body, err := render.Render(sub, opts)
	if err != nil {
		return nil, RenderMeta{}, err
	}

	meta := RenderMeta{
		Version:        version,
		ContentType:    "text/yaml; charset=utf-8",
		Filename:       profile.FilenameFor(username),
		ProfileTitle:   profile.TitleFor(username),
		UpdateInterval: profile.UpdateInterval,
	}

	return body, meta, nil
}
