//go:build integration

package proxies_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/mihomo"
	"github.com/postlog/subgen/internal/repository/configs"
	"github.com/postlog/subgen/internal/repository/dbtest"
	"github.com/postlog/subgen/internal/repository/nodes"
	"github.com/postlog/subgen/internal/repository/proxies"
	"github.com/postlog/subgen/internal/repository/routing"
	"github.com/postlog/subgen/internal/repository/users"
	"github.com/postlog/subgen/internal/utils"
)

func TestRepository_CRUDAndBindings(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	db := dbtest.OpenDB(t)
	nodesRepo := nodes.New(db)
	routingRepo := routing.New(db)
	repo := proxies.New(db)

	nodeID, err := nodesRepo.Create(ctx, entity.Node{
		Name:          "NL1",
		VPNHost:       "nl1.example",
		PanelBaseURL:  "https://nl1.example:61001",
		PanelBasePath: "/p/",
		Token:         "tok",
		Inbounds:      []entity.Inbound{{Name: "vless", Port: 443, Kind: entity.InboundKindVLESS}},
	})
	require.NoError(t, err)

	baseID := dbtest.SeedConfig(t, db)

	err = routingRepo.SaveMihomoConfig(ctx, baseID, dbtest.Draft(nil, nil, []mihomo.RuleProvider{
		{Name: "mirrored-list", Source: mihomo.RuleProviderExternal, Behavior: "domain", Format: "mrs", Mirror: true, URL: "https://example.com/a.mrs", Interval: 3600, MirrorInterval: 3600},
		{Name: "direct-list", Source: mihomo.RuleProviderExternal, Behavior: "domain", Format: "mrs", Mirror: false, URL: "https://example.com/b.mrs", Interval: 3600},
		{Name: "authored-list", Source: mihomo.RuleProviderAuthored, Behavior: "classical", Format: "text", Interval: 3600, Matchers: []mihomo.RoutingRule{{Type: "DOMAIN", Value: utils.Ptr("example.com")}}},
	}, "", mihomo.Profile{}))
	require.NoError(t, err)

	mirrored, err := repo.ListMirroredProviders(ctx)
	require.NoError(t, err)
	require.Len(t, mirrored, 1)
	require.Equal(t, "mirrored-list", mirrored[0].Name)
	require.Nil(t, mirrored[0].UserID)
	require.Empty(t, mirrored[0].UserName)

	p1ID, err := repo.Create(ctx, entity.OutboundProxy{
		Name:          "RU1 SOCKS5",
		URL:           "socks5://172.18.0.1:10898",
		Enabled:       true,
		NodeIDs:       []int64{nodeID},
		RuleProviders: []entity.RuleProviderTarget{{ConfigID: baseID, Name: "mirrored-list"}},
	})
	require.NoError(t, err)

	p2ID, err := repo.Create(ctx, entity.OutboundProxy{
		Name:          "KZ1 SOCKS5",
		URL:           "socks5://172.18.0.1:10899",
		Enabled:       true,
		NodeIDs:       []int64{nodeID},
		RuleProviders: []entity.RuleProviderTarget{{ConfigID: baseID, Name: "mirrored-list"}},
	})
	require.NoError(t, err)

	// Duplicate name is rejected.
	_, err = repo.Create(ctx, entity.OutboundProxy{Name: "RU1 SOCKS5", URL: "http://127.0.0.1:8080", Enabled: true})
	require.ErrorIs(t, err, entity.ErrProxyNameTaken)

	// Both enabled proxies resolve for the overlapping node and mirrored provider.
	rpURLs, err := repo.EnabledURLsByRuleProvider(ctx, baseID, "mirrored-list")
	require.NoError(t, err)
	require.Equal(t, []string{"socks5://172.18.0.1:10898", "socks5://172.18.0.1:10899"}, rpURLs)

	idURLs, err := repo.EnabledURLsByIDs(ctx, []int64{p1ID, p2ID})
	require.NoError(t, err)
	require.Equal(t, []string{"socks5://172.18.0.1:10898", "socks5://172.18.0.1:10899"}, idURLs)

	// Node lookup loads both ProxyIDs and enabled ProxyURLs.
	loadedNode, err := nodesRepo.Get(ctx, nodeID)
	require.NoError(t, err)
	require.Equal(t, []int64{p1ID, p2ID}, loadedNode.ProxyIDs)
	require.Equal(t, []string{"socks5://172.18.0.1:10898", "socks5://172.18.0.1:10899"}, loadedNode.ProxyURLs)

	// Disable p2: only p1 remains active.
	err = repo.Update(ctx, entity.OutboundProxy{
		ID:            p2ID,
		Name:          "KZ1 SOCKS5",
		URL:           "socks5://172.18.0.1:10899",
		Enabled:       false,
		NodeIDs:       []int64{nodeID},
		RuleProviders: []entity.RuleProviderTarget{{ConfigID: baseID, Name: "mirrored-list"}},
	})
	require.NoError(t, err)

	rpURLs, err = repo.EnabledURLsByRuleProvider(ctx, baseID, "mirrored-list")
	require.NoError(t, err)
	require.Equal(t, []string{"socks5://172.18.0.1:10898"}, rpURLs)

	// SaveMihomoConfig recreates mihomo_rule_providers rows with fresh IDs; binding survives.
	err = routingRepo.SaveMihomoConfig(ctx, baseID, dbtest.Draft(nil, nil, []mihomo.RuleProvider{
		{Name: "mirrored-list", Source: mihomo.RuleProviderExternal, Behavior: "domain", Format: "mrs", Mirror: true, URL: "https://example.com/a-v2.mrs", Interval: 3600, MirrorInterval: 3600},
	}, "", mihomo.Profile{}))
	require.NoError(t, err)

	got, err := repo.Get(ctx, p1ID)
	require.NoError(t, err)
	require.Equal(t, []entity.RuleProviderTarget{{ConfigID: baseID, Name: "mirrored-list"}}, got.RuleProviders)

	// Editing ProxyIDs on SaveMihomoConfig updates outbound_proxy_rule_providers and
	// round-trips through RuleProviders.
	err = routingRepo.SaveMihomoConfig(ctx, baseID, dbtest.Draft(nil, nil, []mihomo.RuleProvider{
		{
			Name: "mirrored-list", Source: mihomo.RuleProviderExternal, Behavior: "domain",
			Format: "mrs", Mirror: true, URL: "https://example.com/a-v2.mrs",
			Interval: 3600, MirrorInterval: 3600, ProxyIDs: []int64{p1ID, p2ID},
		},
	}, "", mihomo.Profile{}))
	require.NoError(t, err)

	savedProviders, err := routingRepo.RuleProviders(ctx, baseID)
	require.NoError(t, err)
	require.Len(t, savedProviders, 1)
	require.Equal(t, []int64{p1ID, p2ID}, savedProviders[0].ProxyIDs)

	// Invalid node_id, missing/non-mirrored provider_name, or missing proxy_id are rejected with domain errors (not raw FK 787).
	_, err = repo.Create(ctx, entity.OutboundProxy{
		Name:    "BadNode",
		URL:     "http://127.0.0.1:8080",
		Enabled: true,
		NodeIDs: []int64{99999},
	})
	require.ErrorIs(t, err, entity.ErrValidationProxyTarget)

	_, err = repo.Create(ctx, entity.OutboundProxy{
		Name:          "BadProvider",
		URL:           "http://127.0.0.1:8080",
		Enabled:       true,
		RuleProviders: []entity.RuleProviderTarget{{ConfigID: baseID, Name: "nonexistent"}},
	})
	require.ErrorIs(t, err, entity.ErrValidationProxyTarget)

	// Atomic node update replaces bindings in the same tx and rejects unknown proxy IDs.
	nodeSnap, err := nodesRepo.Get(ctx, nodeID)
	require.NoError(t, err)

	nodeSnap.ProxyIDs = []int64{99999}
	require.ErrorIs(t, nodesRepo.Update(ctx, nodeID, *nodeSnap, false), entity.ErrProxyNotFound)

	nodeSnap.ProxyIDs = []int64{p2ID}
	require.NoError(t, nodesRepo.Update(ctx, nodeID, *nodeSnap, false))

	reloadedNode, err := nodesRepo.Get(ctx, nodeID)
	require.NoError(t, err)
	require.Equal(t, []int64{p2ID}, reloadedNode.ProxyIDs)

	// Batch lookup returns all enabled provider proxy URLs in one query.
	byTarget, err := repo.EnabledURLsByRuleProviders(ctx)
	require.NoError(t, err)
	require.Equal(t, []string{"socks5://172.18.0.1:10898"}, byTarget[entity.RuleProviderTarget{ConfigID: baseID, Name: "mirrored-list"}])

	// CloneConfig copies outbound_proxy_rule_providers into a user's new custom config.
	usersRepo := users.New(db, "secret")
	u := &entity.User{Name: "alice", SubID: "sub-alice"}
	require.NoError(t, usersRepo.Create(ctx, u))

	configsRepo := configs.New(db, routingRepo)
	customID, err := configsRepo.CreateUserConfig(ctx, u.ID, entity.ConfigKindMihomo)
	require.NoError(t, err)

	clonedURLs, err := repo.EnabledURLsByRuleProvider(ctx, customID, "mirrored-list")
	require.NoError(t, err)
	require.Equal(t, []string{"socks5://172.18.0.1:10898"}, clonedURLs)

	all, err := repo.List(ctx)
	require.NoError(t, err)
	require.Len(t, all, 2)

	// Delete cascades cleanly.
	require.NoError(t, repo.Delete(ctx, p1ID))
	require.ErrorIs(t, repo.Delete(ctx, p1ID), entity.ErrProxyNotFound)
}
