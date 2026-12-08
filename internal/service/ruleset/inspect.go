package ruleset

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/mihomo"
)

// InspectMirrors lists mirrored rule-providers (optionally scoped to configID) along with
// their on-disk cache state and current mirror_catalog_revision.
func (m *Mirror) InspectMirrors(ctx context.Context, publicBase string, configID *int64) ([]entity.MirrorProviderStatus, int64, error) {
	rev, err := m.routing.MirrorRevision(ctx)
	if err != nil {
		return nil, 0, fmt.Errorf("read mirror catalog revision: %w", err)
	}

	providers, err := m.routing.MirroredProvidersDetailed(ctx, configID)
	if err != nil {
		return nil, 0, fmt.Errorf("list mirrored providers detailed: %w", err)
	}

	base := strings.TrimRight(strings.TrimSpace(publicBase), "/")
	now := time.Now()
	out := make([]entity.MirrorProviderStatus, 0, len(providers))

	for _, info := range providers {
		p := mihomo.RuleProvider{
			ConfigID:       info.ConfigID,
			Name:           info.Name,
			Format:         info.Format,
			URL:            info.URL,
			Mirror:         true,
			MirrorInterval: info.MirrorInterval,
		}

		ttl := defaultTTL
		if info.MirrorInterval > 0 {
			ttl = time.Duration(info.MirrorInterval) * time.Second
		}

		path := m.path(p)
		st := entity.MirrorProviderStatus{
			MirroredProviderInfo: info,
			PublicURL:            fmt.Sprintf("%s/rules/%s?config=%d", base, info.File, info.ConfigID),
		}

		if fi, err := os.Stat(path); err == nil {
			age := max(now.Sub(fi.ModTime()), 0)
			st.Cached = true
			st.SizeBytes = fi.Size()
			st.LastModified = fi.ModTime().Unix()
			st.AgeSeconds = int64(age.Seconds())
			st.Stale = age >= ttl
		} else if errors.Is(err, os.ErrNotExist) {
			st.Stale = true
		}

		if lfi, err := os.Stat(path + ".lock"); err == nil {
			if lfi.Size() > 0 && now.Sub(lfi.ModTime()) < 5*time.Second {
				st.RecentErrorState = true
			}
		}

		out = append(out, st)
	}

	return out, rev, nil
}
