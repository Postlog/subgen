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
	assert.Equal(t, mihomo.GroupSelect, group.Type)
	assert.Equal(t, map[int64]string{10: "Moscow", 20: "Amsterdam"}, groupAliases)
	require.Len(t, group.Members, 3)
	assert.Equal(t, mihomo.PolicyDirect, group.Members[0].Kind)
	assert.Equal(t, int64(20), *group.Members[1].InboundID)
	assert.Equal(t, int64(10), *group.Members[2].InboundID)
	assert.Equal(t, "RU Backup", group.Members[2].Alias)

	_, _, found, err = repo.GroupForProxies(t.Context(), 7, "StaticOnly")
	require.NoError(t, err)
	assert.False(t, found)

	_, _, found, err = repo.GroupForProxies(t.Context(), 7, "Missing")
	require.NoError(t, err)
	assert.False(t, found)

	alias, found, err := repo.InboundProxyAlias(t.Context(), 7, 10)
	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, "Moscow", alias)

	_, found, err = repo.InboundProxyAlias(t.Context(), 7, 20)
	require.NoError(t, err)
	assert.False(t, found)

	// Revision semantics: live-only changes (inbound aliases, reordering/aliasing
	// provider-delivered members including DIRECT/REJECT) must NOT advance revision.
	_, revInitial, err := repo.SubscriptionProfile(t.Context(), 7)
	require.NoError(t, err)

	liveEdit := draft
	liveEdit.InboundAliases = map[int64]string{10: "Moscow Renamed", 20: "NL Renamed"}
	liveEdit.Groups = []mihomo.GroupDraft{
		{Name: "Auto", Type: mihomo.GroupSelect, Members: []mihomo.RefDraft{
			{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr[int64](10), Alias: "RU Primary"},
			{Kind: mihomo.PolicyDirect, Alias: "No VPN"},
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

	// Marking an inbound as explicit default-selected embeds its display name in the
	// main YAML, so renaming its InboundAlias MUST advance revision.
	defaultDraft := structural
	defaultDraft.Groups = []mihomo.GroupDraft{
		{Name: "Auto", Type: mihomo.GroupSelect, Members: []mihomo.RefDraft{
			{Kind: mihomo.PolicyInbound, InboundID: utils.Ptr[int64](10), Default: true},
			{Kind: mihomo.PolicyDirect, Alias: "No VPN"},
		}},
		structural.Groups[1],
	}
	require.NoError(t, repo.SaveMihomoConfig(t.Context(), baseCfg, defaultDraft))

	_, revBeforeDefaultAlias, err := repo.SubscriptionProfile(t.Context(), 7)
	require.NoError(t, err)

	defaultAliasEdit := defaultDraft
	defaultAliasEdit.InboundAliases = map[int64]string{10: "Moscow Default Renamed", 20: "NL Renamed"}
	require.NoError(t, repo.SaveMihomoConfig(t.Context(), baseCfg, defaultAliasEdit))

	_, revAfterDefaultAlias, err := repo.SubscriptionProfile(t.Context(), 7)
	require.NoError(t, err)
	assert.Equal(t, revBeforeDefaultAlias.Revision+1, revAfterDefaultAlias.Revision)
}
