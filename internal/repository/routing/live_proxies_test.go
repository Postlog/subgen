//go:build integration

package routing_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/postlog/subgen/internal/mihomo"
	"github.com/postlog/subgen/internal/repository/dbtest"
	"github.com/postlog/subgen/internal/repository/routing"
	"github.com/postlog/subgen/internal/utils"
)

func TestRepository_LiveProxiesQueriesAndRevisions(t *testing.T) {
	t.Parallel()

	db := dbtest.OpenDB(t)
	repo := routing.New(db)
	baseCfg := dbtest.SeedConfig(t, db)

	_, err := db.ExecContext(t.Context(), `INSERT INTO users(id,name,sub_id,created_at) VALUES(7,'alice','s',0)`)
	require.NoError(t, err)

	_, err = db.ExecContext(t.Context(), `INSERT INTO nodes(id,name,vpn_host,panel_base_url,panel_base_path,token,created_at) VALUES(1,'N1','n1.test','http://p','','tok',0)`)
	require.NoError(t, err)

	_, err = db.ExecContext(t.Context(), `INSERT INTO node_inbounds(id,node_id,inbound_port,name,kind) VALUES(10,1,443,'ru-1','vless'),(20,1,8443,'nl-1','vless')`)
	require.NoError(t, err)

	draft := mihomo.ConfigDraft{
		InboundAliases: map[int64]string{10: "Moscow", 20: "Amsterdam"},
		Groups: []mihomo.GroupDraft{
			{Name: "Auto", Type: mihomo.GroupSelect, Members: []mihomo.RefDraft{
				{Kind: mihomo.PolicyDirect},
				{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr[int64](20)},
				{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr[int64](10), Alias: "RU Backup"},
			}},
			{Name: "StaticOnly", Type: mihomo.GroupSelect, Members: []mihomo.RefDraft{
				{Kind: mihomo.PolicyDirect},
			}},
		},
		Rules: []mihomo.RuleDraft{
			{Type: mihomo.RuleDomain, Value: utils.Ptr("example.com"), Target: &mihomo.RefDraft{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr[int64](10)}},
			{Type: mihomo.RuleMatch, Target: &mihomo.RefDraft{Kind: mihomo.PolicyGroup, GroupIdx: utils.Ptr(0)}},
		},
		Profile: mihomo.Profile{Title: "Demo", Filename: "demo.yaml", UpdateInterval: 1, ProxiesInterval: 3600},
	}
	require.NoError(t, repo.SaveMihomoConfig(t.Context(), baseCfg, draft))

	// Narrow queries return only the targeted data.
	aliases, err := repo.EffectiveInboundAliases(t.Context(), 7)
	require.NoError(t, err)
	assert.Equal(t, map[int64]string{10: "Moscow", 20: "Amsterdam"}, aliases)

	group, groupAliases, found, err := repo.GroupForProxies(t.Context(), 7, "Auto")
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, map[int64]string{10: "Moscow", 20: "Amsterdam"}, groupAliases)
	require.Len(t, group.Members, 2)
	assert.Equal(t, int64(20), *group.Members[0].InboundID)
	assert.Equal(t, int64(10), *group.Members[1].InboundID)
	assert.Equal(t, "RU Backup", group.Members[1].Alias)

	_, _, found, err = repo.GroupForProxies(t.Context(), 7, "StaticOnly")
	require.NoError(t, err)
	assert.False(t, found)

	_, _, found, err = repo.GroupForProxies(t.Context(), 7, "Missing")
	require.NoError(t, err)
	assert.False(t, found)

	found, err = repo.HasInboundProxyProvider(t.Context(), 7, 10)
	require.NoError(t, err)
	assert.True(t, found)

	found, err = repo.HasInboundProxyProvider(t.Context(), 7, 20)
	require.NoError(t, err)
	assert.False(t, found)

	// Revision semantics: live-only changes (inbound aliases, reordering/aliasing inbound
	// members while keeping hasInbound=true) must NOT advance the subscription revision.
	_, revInitial, err := repo.SubscriptionProfile(t.Context(), 7)
	require.NoError(t, err)

	liveEdit := draft
	liveEdit.InboundAliases = map[int64]string{10: "Moscow Renamed", 20: "NL Renamed"}
	liveEdit.Groups = []mihomo.GroupDraft{
		{Name: "Auto", Type: mihomo.GroupSelect, Members: []mihomo.RefDraft{
			{Kind: mihomo.PolicyDirect},
			{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr[int64](10), Alias: "RU Primary"},
		}},
		draft.Groups[1],
	}
	require.NoError(t, repo.SaveMihomoConfig(t.Context(), baseCfg, liveEdit))

	_, revAfterLive, err := repo.SubscriptionProfile(t.Context(), 7)
	require.NoError(t, err)
	assert.Equal(t, revInitial.Revision, revAfterLive.Revision)

	// Structural change (adding an inbound to StaticOnly flips hasInbound false->true) MUST advance revision.
	structural := liveEdit
	structural.Groups = []mihomo.GroupDraft{
		liveEdit.Groups[0],
		{Name: "StaticOnly", Type: mihomo.GroupSelect, Members: []mihomo.RefDraft{
			{Kind: mihomo.PolicyDirect},
			{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr[int64](20)},
		}},
	}
	require.NoError(t, repo.SaveMihomoConfig(t.Context(), baseCfg, structural))

	_, revAfterStructural, err := repo.SubscriptionProfile(t.Context(), 7)
	require.NoError(t, err)
	assert.Equal(t, revInitial.Revision+1, revAfterStructural.Revision)

	// Per-inbound providers must also be authorized for inbounds inside mixed ordered
	// select/fallback/relay groups where an inbound precedes a static member, while staying
	// unauthorized for static-first or pure-inbound groups (which use native group providers).
	_, err = db.ExecContext(t.Context(), `INSERT INTO node_inbounds(id,node_id,inbound_port,name,kind) VALUES(30,1,21443,'ru-zapret','hysteria2'),(40,1,21444,'kz-hop','hysteria2'),(50,1,21445,'static-first-only','hysteria2'),(60,1,21446,'work-select','hysteria2')`)
	require.NoError(t, err)

	orderedDraft := mihomo.ConfigDraft{
		InboundAliases: map[int64]string{30: "Zapret", 40: "KZ Hop", 50: "StaticFirst", 60: "WorkSel"},
		Groups: []mihomo.GroupDraft{
			{Name: "Blocked", Type: mihomo.GroupSelect, Members: []mihomo.RefDraft{
				{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr[int64](20)},
			}},
			// Mixed fallback with inbound BEFORE static group -> needs per-inbound wrapper for 30.
			{Name: "YTAuto", Type: mihomo.GroupFallback, Hidden: true, Members: []mihomo.RefDraft{
				{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr[int64](30)},
				{Kind: mihomo.PolicyGroup, GroupIdx: utils.Ptr(0)},
			}},
			// Mixed relay with [inbound(30), DIRECT, inbound(40)] -> wraps BOTH 30 and 40.
			{Name: "Chain", Type: mihomo.GroupRelay, Members: []mihomo.RefDraft{
				{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr[int64](30)},
				{Kind: mihomo.PolicyDirect},
				{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr[int64](40)},
			}},
			// Static-first fallback [DIRECT, inbound(50)] -> uses native group provider, NOT per-inbound.
			{Name: "StaticFirstFB", Type: mihomo.GroupFallback, Members: []mihomo.RefDraft{
				{Kind: mihomo.PolicyDirect},
				{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr[int64](50)},
			}},
			// Mixed select with inbound BEFORE static member -> needs per-inbound wrapper for 60.
			{Name: "WorkProto", Type: mihomo.GroupSelect, Members: []mihomo.RefDraft{
				{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr[int64](60)},
				{Kind: mihomo.PolicyDirect, Alias: "No VPN"},
			}},
		},
		Rules: []mihomo.RuleDraft{
			{Type: mihomo.RuleMatch, Target: &mihomo.RefDraft{Kind: mihomo.PolicyGroup, GroupIdx: utils.Ptr(1)}},
		},
		Profile: mihomo.Profile{Title: "Demo", Filename: "demo.yaml", UpdateInterval: 1, ProxiesInterval: 3600},
	}
	require.NoError(t, repo.SaveMihomoConfig(t.Context(), baseCfg, orderedDraft))

	found, err = repo.HasInboundProxyProvider(t.Context(), 7, 30)
	require.NoError(t, err)
	assert.True(t, found)

	found, err = repo.HasInboundProxyProvider(t.Context(), 7, 40)
	require.NoError(t, err)
	assert.True(t, found)

	found, err = repo.HasInboundProxyProvider(t.Context(), 7, 60)
	require.NoError(t, err)
	assert.True(t, found, "mixed select with inbound before static needs per-inbound provider")

	found, err = repo.HasInboundProxyProvider(t.Context(), 7, 50)
	require.NoError(t, err)
	assert.False(t, found, "static-first fallback uses group provider rather than per-inbound provider")

	found, err = repo.HasInboundProxyProvider(t.Context(), 7, 20)
	require.NoError(t, err)
	assert.False(t, found, "pure-inbound select uses group provider rather than per-inbound provider")

	// Renaming the InboundAlias of an inbound wrapped in a mixed ordered select group
	// changes the named wrapper in the main YAML, so revision MUST advance.
	_, revBeforeAlias, err := repo.SubscriptionProfile(t.Context(), 7)
	require.NoError(t, err)

	orderedAliasEdit := orderedDraft
	orderedAliasEdit.InboundAliases = map[int64]string{30: "Zapret", 40: "KZ Hop", 50: "StaticFirst", 60: "WorkSel Renamed"}
	require.NoError(t, repo.SaveMihomoConfig(t.Context(), baseCfg, orderedAliasEdit))

	_, revAfterAlias, err := repo.SubscriptionProfile(t.Context(), 7)
	require.NoError(t, err)
	assert.Equal(t, revBeforeAlias.Revision+1, revAfterAlias.Revision)
}
