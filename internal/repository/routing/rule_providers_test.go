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

// RuleProviders reads back all rule-providers in their saved order, with the mirror flag
// round-tripped from its integer column. It can be populated by SaveMihomoConfig or
// SetRuleProvider; here SaveMihomoConfig seeds the set.
func TestRepository_RuleProviders(t *testing.T) {
	t.Parallel()

	t.Run("empty", func(t *testing.T) {
		t.Parallel()
		got, err := routing.New(dbtest.OpenDB(t)).RuleProviders(t.Context(), 0)
		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("success.order_and_mirror_flag", func(t *testing.T) {
		t.Parallel()
		db := dbtest.OpenDB(t)
		repo := routing.New(db)
		cfg := dbtest.SeedConfig(t, db)

		// Inserted out of name order ("zeta" before "alpha") to verify the saved order.
		want := []mihomo.RuleProvider{
			{Name: "zeta", Source: mihomo.RuleProviderExternal, Behavior: "ipcidr", Format: "mrs", Mirror: false, URL: "http://z", Interval: 86400},
			{Name: "alpha", Source: mihomo.RuleProviderExternal, Behavior: "domain", Format: "yaml", Mirror: true, URL: "http://a", Interval: 3600, MirrorInterval: 600},
		}
		require.NoError(t, repo.SaveMihomoConfig(t.Context(), cfg, dbtest.Draft(nil, nil, want, "", mihomo.Profile{})))

		got, err := repo.RuleProviders(t.Context(), cfg)
		require.NoError(t, err)
		require.Len(t, got, 2)

		// Preserve the order chosen in the editor.
		assert.Equal(t, "zeta", got[0].Name)
		assert.Equal(t, "alpha", got[1].Name)

		// alpha round-trips every field, mirror=true. ID is assigned by the DB.
		require.NotZero(t, got[0].ID)
		assert.Equal(t, mihomo.RuleProvider{
			ID:   got[1].ID,
			Name: "alpha", Source: mihomo.RuleProviderExternal, Behavior: "domain", Format: "yaml", Mirror: true,
			URL: "http://a", Interval: 3600, MirrorInterval: 600,
		}, got[1])
		// zeta has mirror=false.
		assert.False(t, got[0].Mirror)
	})

	t.Run("success.authored_matchers_and_clone", func(t *testing.T) {
		t.Parallel()
		db := dbtest.OpenDB(t)
		repo := routing.New(db)
		srcCfg := dbtest.SeedConfig(t, db)

		want := []mihomo.RuleProvider{{
			Name: "reject-own", Source: mihomo.RuleProviderAuthored, Behavior: "classical", Format: "text", Interval: 1800,
			Matchers: []mihomo.RoutingRule{
				{Type: mihomo.RuleIPCIDR, Value: utils.Ptr("10.0.0.0/8"), NoResolve: utils.Ptr(true)},
				{Type: mihomo.RuleAnd, Children: []mihomo.RoutingRule{
					{Type: mihomo.RuleNetwork, Value: utils.Ptr("udp")},
					{Type: mihomo.RuleIPCIDR, Value: utils.Ptr("192.168.0.0/16"), NoResolve: utils.Ptr(true)},
				}},
			},
		}}
		require.NoError(t, repo.SaveMihomoConfig(t.Context(), srcCfg, dbtest.Draft(nil, nil, want, "", mihomo.Profile{})))

		got, err := repo.RuleProviders(t.Context(), srcCfg)
		require.NoError(t, err)
		require.Len(t, got, 1)
		assert.Equal(t, mihomo.RuleProviderAuthored, got[0].Source)
		require.Len(t, got[0].Matchers, 2)
		assert.Equal(t, mihomo.RuleIPCIDR, got[0].Matchers[0].Type)
		require.NotNil(t, got[0].Matchers[0].NoResolve)
		assert.True(t, *got[0].Matchers[0].NoResolve)
		require.Len(t, got[0].Matchers[1].Children, 2)
		require.NotNil(t, got[0].Matchers[1].Children[1].NoResolve)
		assert.True(t, *got[0].Matchers[1].Children[1].NoResolve)

		// Clone into a second config row and verify deep matcher copy with independent IDs.
		var dstCfg int64
		require.NoError(t, db.QueryRowContext(t.Context(),
			`INSERT INTO subscription_configs(user_id,kind,created_at) VALUES(NULL,'other',0) RETURNING id`).Scan(&dstCfg))

		tx, err := db.BeginTx(t.Context(), nil)
		require.NoError(t, err)
		require.NoError(t, repo.CloneConfig(t.Context(), tx, srcCfg, dstCfg))
		require.NoError(t, tx.Commit())

		cloned, err := repo.RuleProviders(t.Context(), dstCfg)
		require.NoError(t, err)
		require.Len(t, cloned, 1)
		assert.NotEqual(t, got[0].ID, cloned[0].ID)
		require.Len(t, cloned[0].Matchers, 2)
		assert.NotEqual(t, got[0].Matchers[0].ID, cloned[0].Matchers[0].ID)
		require.NotNil(t, cloned[0].Matchers[0].NoResolve)
		assert.True(t, *cloned[0].Matchers[0].NoResolve)
		require.Len(t, cloned[0].Matchers[1].Children, 2)
		assert.Equal(t, "192.168.0.0/16", *cloned[0].Matchers[1].Children[1].Value)
		require.NotNil(t, cloned[0].Matchers[1].Children[1].NoResolve)
		assert.True(t, *cloned[0].Matchers[1].Children[1].NoResolve)
	})

	t.Run("success.narrow_authored_lookup_and_profile_split", func(t *testing.T) {
		t.Parallel()
		db := dbtest.OpenDB(t)
		repo := routing.New(db)
		baseCfg := dbtest.SeedConfig(t, db)

		_, err := db.ExecContext(t.Context(), `INSERT INTO users(id,name,sub_id,created_at) VALUES(7,'alice','s',0)`)
		require.NoError(t, err)

		provs := []mihomo.RuleProvider{
			{Name: "ext", Source: mihomo.RuleProviderExternal, Behavior: "domain", Format: "mrs", URL: "https://x/a.mrs", Interval: 3600},
			{
				Name: "own", Source: mihomo.RuleProviderAuthored, Behavior: "classical", Format: "text", Interval: 1800,
				Matchers: []mihomo.RoutingRule{
					{Type: mihomo.RuleDomainSuffix, Value: utils.Ptr("base.example")},
				},
			},
		}
		require.NoError(t, repo.SaveMihomoConfig(t.Context(), baseCfg, dbtest.Draft(nil, nil, provs, "", mihomo.Profile{})))

		// SubscriptionProfile omits authored matchers (not needed for main YAML); EditorProfile loads them.
		subProf, _, err := repo.SubscriptionProfile(t.Context(), 7)
		require.NoError(t, err)
		require.Len(t, subProf.Providers, 2)
		assert.Empty(t, subProf.Providers[1].Matchers)

		edProf, _, err := repo.EditorProfile(t.Context(), nil)
		require.NoError(t, err)
		require.Len(t, edProf.Providers[1].Matchers, 1)

		// Narrow lookup resolves authored provider from base config and ignores external/missing.
		got, found, err := repo.AuthoredRuleProviderMatchers(t.Context(), 7, "own")
		require.NoError(t, err)
		require.True(t, found)
		require.Len(t, got, 1)
		assert.Equal(t, "base.example", *got[0].Value)

		_, found, err = repo.AuthoredRuleProviderMatchers(t.Context(), 7, "ext")
		require.NoError(t, err)
		assert.False(t, found)

		_, found, err = repo.AuthoredRuleProviderMatchers(t.Context(), 7, "missing")
		require.NoError(t, err)
		assert.False(t, found)

		// Personal config overrides base config in narrow lookup.
		var customCfg int64
		require.NoError(t, db.QueryRowContext(t.Context(),
			`INSERT INTO subscription_configs(user_id,kind,created_at) VALUES(7,'mihomo',0) RETURNING id`).Scan(&customCfg))

		customProvs := []mihomo.RuleProvider{{
			Name: "own", Source: mihomo.RuleProviderAuthored, Behavior: "classical", Format: "text", Interval: 900,
			Matchers: []mihomo.RoutingRule{{Type: mihomo.RuleDomain, Value: utils.Ptr("custom.example")}},
		}}
		require.NoError(t, repo.SaveMihomoConfig(t.Context(), customCfg, dbtest.Draft(nil, nil, customProvs, "", mihomo.Profile{})))

		got, found, err = repo.AuthoredRuleProviderMatchers(t.Context(), 7, "own")
		require.NoError(t, err)
		require.True(t, found)
		require.Len(t, got, 1)
		assert.Equal(t, "custom.example", *got[0].Value)

		// Editing authored matchers alone is live-delivered and must not bump the
		// subscription revision; changing provider metadata (e.g. interval) must bump it.
		_, revBefore, err := repo.SubscriptionProfile(t.Context(), 7)
		require.NoError(t, err)

		customProvs[0].Matchers = append(customProvs[0].Matchers, mihomo.RoutingRule{
			Type: mihomo.RuleDomainSuffix, Value: utils.Ptr("added-live.example"),
		})
		require.NoError(t, repo.SaveMihomoConfig(t.Context(), customCfg, dbtest.Draft(nil, nil, customProvs, "", mihomo.Profile{})))

		_, revAfterLive, err := repo.SubscriptionProfile(t.Context(), 7)
		require.NoError(t, err)
		assert.Equal(t, revBefore.Revision, revAfterLive.Revision)

		customProvs[0].Interval = 600
		require.NoError(t, repo.SaveMihomoConfig(t.Context(), customCfg, dbtest.Draft(nil, nil, customProvs, "", mihomo.Profile{})))

		_, revAfterMeta, err := repo.SubscriptionProfile(t.Context(), 7)
		require.NoError(t, err)
		assert.Equal(t, revBefore.Revision+1, revAfterMeta.Revision)
	})

	t.Run("success.large_matcher_batch_chunks_under_sqlite_var_limit", func(t *testing.T) {
		t.Parallel()
		db := dbtest.OpenDB(t)
		repo := routing.New(db)
		cfg := dbtest.SeedConfig(t, db)

		// 5000 rows * 7 cols = 35000 vars > SQLITE_MAX_VARIABLE_NUMBER (32766).
		const total = 5000

		matchers := make([]mihomo.RoutingRule, total)
		for i := range total {
			matchers[i] = mihomo.RoutingRule{Type: mihomo.RuleDomain, Value: utils.Ptr("example.com")}
		}

		provs := []mihomo.RuleProvider{{
			Name: "bulk", Source: mihomo.RuleProviderAuthored, Behavior: "classical", Format: "text", Interval: 3600,
			Matchers: matchers,
		}}
		require.NoError(t, repo.SaveMihomoConfig(t.Context(), cfg, dbtest.Draft(nil, nil, provs, "", mihomo.Profile{})))

		got, err := repo.RuleProviders(t.Context(), cfg)
		require.NoError(t, err)
		require.Len(t, got, 1)
		assert.Len(t, got[0].Matchers, total)
	})
}
