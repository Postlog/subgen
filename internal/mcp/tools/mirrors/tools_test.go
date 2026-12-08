package mirrors

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/postlog/subgen/internal/entity"
	mcpserver "github.com/postlog/subgen/internal/mcp/server"
	"github.com/postlog/subgen/internal/netproxy"
)

func buildMirrorServiceMock(ctrl *gomock.Controller, setup func(m *MockmirrorService)) *MockmirrorService {
	m := NewMockmirrorService(ctrl)
	if setup != nil {
		setup(m)
	}

	return m
}

func buildCheckerMock(ctrl *gomock.Controller, setup func(m *MockproviderChecker)) *MockproviderChecker {
	m := NewMockproviderChecker(ctrl)
	if setup != nil {
		setup(m)
	}

	return m
}

func TestTools_Mirrors(t *testing.T) {
	t.Parallel()

	t.Run("list_mirrored_providers", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		mirror := buildMirrorServiceMock(ctrl, func(m *MockmirrorService) {
			m.EXPECT().InspectMirrors(gomock.Any(), "https://sub.example", (*int64)(nil)).Return(
				[]entity.MirrorProviderStatus{
					{
						MirroredProviderInfo: entity.MirroredProviderInfo{
							ConfigID: 1, Name: "direct", Format: "text", File: "direct.txt",
						},
						PublicURL: "https://sub.example/rules/direct.txt?config=1",
						Cached:    true,
						SizeBytes: 1234,
					},
				},
				int64(7),
				nil,
			)
		})

		_, out, err := New(mirror, nil, nil, "https://sub.example").ListMirroredProviders(t.Context(), nil, ListMirrorsInput{})
		require.NoError(t, err)
		assert.Equal(t, int64(7), out.CatalogRevision)
		require.Len(t, out.Providers, 1)
		assert.Equal(t, int64(1234), *out.Providers[0].SizeBytes)
	})

	t.Run("check_rule_provider_invalid_format", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		_, _, err := New(nil, buildCheckerMock(ctrl, nil), nil, "").CheckRuleProvider(t.Context(), nil, CheckProviderInput{
			URL:    "https://example.com/a.bin",
			Format: "json",
		})

		var te *mcpserver.ToolError
		require.ErrorAs(t, err, &te)
		assert.Equal(t, mcpserver.ErrCodeValidation, te.Code)
	})

	t.Run("check_rule_provider_ok", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		chk := buildCheckerMock(ctrl, func(m *MockproviderChecker) {
			m.EXPECT().Check(gomock.Any(), "https://example.com/a.txt", "text").Return(entity.RulesetCheckResult{
				Outcome: entity.RulesetCheckOK,
				Status:  200,
				Size:    42,
			})
		})

		_, out, err := New(nil, chk, nil, "").CheckRuleProvider(t.Context(), nil, CheckProviderInput{
			URL:    "https://example.com/a.txt",
			Format: "text",
		})
		require.NoError(t, err)
		assert.True(t, out.OK)
		assert.Equal(t, "ok", out.Outcome)
		assert.Equal(t, 42, out.SizeBytes)
	})

	t.Run("check_rule_provider_with_proxy_ids", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		px := NewMockproxiesService(ctrl)
		px.EXPECT().ResolveRuleProviderProxyURL(gomock.Any(), []int64{4}, int64(0), "").Return("socks5://127.0.0.1:1080", nil)

		chk := buildCheckerMock(ctrl, func(m *MockproviderChecker) {
			m.EXPECT().Check(gomock.Any(), "https://example.com/a.txt", "text").DoAndReturn(
				func(ctx context.Context, _, _ string) entity.RulesetCheckResult {
					assert.Equal(t, "socks5://127.0.0.1:1080", netproxy.ProxyURLFromContext(ctx))
					return entity.RulesetCheckResult{Outcome: entity.RulesetCheckOK, Status: 200, Size: 10}
				},
			)
		})

		_, out, err := New(nil, chk, px, "").CheckRuleProvider(t.Context(), nil, CheckProviderInput{
			URL:      "https://example.com/a.txt",
			Format:   "text",
			ProxyIDs: []int64{4},
		})
		require.NoError(t, err)
		assert.True(t, out.OK)
	})

	t.Run("refresh_rule_mirrors", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		mirror := buildMirrorServiceMock(ctrl, func(m *MockmirrorService) {
			m.EXPECT().Refresh(gomock.Any(), entity.MirrorRefreshOptions{Force: true}).Return([]entity.MirrorRefreshResult{
				{ConfigID: 1, Name: "p1", File: "p1.txt", Status: "refreshed", SizeBytes: 100, DurationMS: 12},
				{ConfigID: 1, Name: "p2", File: "p2.txt", Status: "skipped_fresh", SizeBytes: 200, DurationMS: 1},
				{ConfigID: 1, Name: "p3", File: "p3.txt", Status: "failed", Error: "timeout", DurationMS: 50},
			}, nil)
		})

		_, out, err := New(mirror, nil, nil, "").RefreshRuleMirrors(t.Context(), nil, RefreshMirrorsInput{Force: true})
		require.NoError(t, err)
		assert.Equal(t, 3, out.Total)
		assert.Equal(t, 1, out.Refreshed)
		assert.Equal(t, 1, out.SkippedFresh)
		assert.Equal(t, 1, out.Failed)
	})
}
