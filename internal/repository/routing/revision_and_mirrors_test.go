//go:build integration

package routing_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/mihomo"
	"github.com/postlog/subgen/internal/repository/dbtest"
	"github.com/postlog/subgen/internal/repository/nodes"
	"github.com/postlog/subgen/internal/repository/routing"
)

func TestRepository_SaveIfRevision_ValidateAliases_And_MirrorsDetailed(t *testing.T) {
	t.Parallel()

	db := dbtest.OpenDB(t)
	nodesRepo := nodes.New(db)
	routingRepo := routing.New(db)

	seeded := dbtest.SeedNode(t, nodesRepo)
	cfgID := dbtest.SeedConfig(t, db)

	draft := dbtest.Draft(
		nil,
		nil,
		[]mihomo.RuleProvider{
			{
				Name:           "geo-list",
				Behavior:       "domain",
				Format:         "text",
				URL:            "https://example.com/list.txt",
				Interval:       3600,
				Mirror:         true,
				MirrorInterval: 1800,
			},
		},
		"mixed-port: 7890\n",
		mihomo.Profile{Title: "subgen", Filename: "subgen.yaml", UpdateInterval: 24},
	)

	// First save with expectedRevision=1 succeeds and bumps revision to 2.
	rev, changed, err := routingRepo.SaveMihomoConfigIfRevision(t.Context(), cfgID, dbtest.Ptr(int64(1)), draft)
	require.NoError(t, err)
	assert.True(t, changed)
	assert.Equal(t, int64(2), rev)

	// Saving identical draft again succeeds with changed=false and revision unchanged.
	rev2, changed2, err := routingRepo.SaveMihomoConfigIfRevision(t.Context(), cfgID, dbtest.Ptr(int64(2)), draft)
	require.NoError(t, err)
	assert.False(t, changed2)
	assert.Equal(t, int64(2), rev2)

	// Stale expectedRevision fails with ErrRevisionMismatch and returns current revision.
	curRev, _, err := routingRepo.SaveMihomoConfigIfRevision(t.Context(), cfgID, dbtest.Ptr(int64(1)), draft)
	assert.ErrorIs(t, err, entity.ErrRevisionMismatch)
	assert.Equal(t, int64(2), curRev)

	// MirroredProvidersDetailed returns the mirrored provider.
	detailed, err := routingRepo.MirroredProvidersDetailed(t.Context(), &cfgID)
	require.NoError(t, err)
	require.Len(t, detailed, 1)
	assert.Equal(t, "geo-list", detailed[0].Name)
	assert.Equal(t, "geo-list.txt", detailed[0].File)

	// ValidateInboundAliases catches missing inbound and reserved alias without mutating DB.
	badDraft := draft
	badDraft.InboundAliases = map[int64]string{99999: "custom"}
	assert.ErrorIs(t, routingRepo.ValidateInboundAliases(t.Context(), badDraft), mihomo.ErrInboundAliasRef)

	reservedDraft := draft
	reservedDraft.InboundAliases = map[int64]string{seeded.Smart.ID: "DIRECT"}
	assert.ErrorIs(t, routingRepo.ValidateInboundAliases(t.Context(), reservedDraft), mihomo.ErrAliasReserved)

	okDraft := draft
	okDraft.InboundAliases = map[int64]string{seeded.Smart.ID: "Fast Route"}
	assert.NoError(t, routingRepo.ValidateInboundAliases(t.Context(), okDraft))

	// Hidden flag and mixed ordered fallback inbound order must affect the main YAML digest.
	fbDraft := draft
	fbDraft.Groups = []mihomo.GroupDraft{
		{
			Name: "yt-auto", Type: mihomo.GroupFallback,
			URL: "https://www.youtube.com/generate_204", Interval: dbtest.Ptr(300), Lazy: dbtest.Ptr(true),
			Members: []mihomo.RefDraft{
				{Kind: mihomo.PolicyInbound, InboundID: dbtest.Ptr(seeded.Smart.ID)},
				{Kind: mihomo.PolicyDirect},
			},
		},
	}
	rev3, changed3, err := routingRepo.SaveMihomoConfigIfRevision(t.Context(), cfgID, dbtest.Ptr(int64(2)), fbDraft)
	require.NoError(t, err)
	assert.True(t, changed3)
	assert.Equal(t, int64(3), rev3)

	// Enabling hidden bumps revision.
	fbDraft.Groups[0].Hidden = true
	rev4, changed4, err := routingRepo.SaveMihomoConfigIfRevision(t.Context(), cfgID, dbtest.Ptr(int64(3)), fbDraft)
	require.NoError(t, err)
	assert.True(t, changed4)
	assert.Equal(t, int64(4), rev4)

	// Swapping an inbound in a live-delivered fallback ([inbound, DIRECT]) stays live
	// and must NOT advance the main YAML revision.
	fbDraft.Groups[0].Members[0].InboundID = dbtest.Ptr(seeded.Force.ID)
	rev5, changed5, err := routingRepo.SaveMihomoConfigIfRevision(t.Context(), cfgID, dbtest.Ptr(int64(4)), fbDraft)
	require.NoError(t, err)
	assert.False(t, changed5)
	assert.Equal(t, int64(4), rev5)
}
