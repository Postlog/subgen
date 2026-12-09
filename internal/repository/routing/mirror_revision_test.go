//go:build integration

package routing_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/postlog/subgen/internal/repository/dbtest"
	"github.com/postlog/subgen/internal/repository/routing"
)

func TestRepository_MirrorRevision(t *testing.T) {
	t.Parallel()
	db := dbtest.OpenDB(t)
	repo := routing.New(db)
	cfg := dbtest.SeedConfig(t, db)
	read := func() int64 {
		t.Helper()
		v, err := repo.MirrorRevision(t.Context())
		require.NoError(t, err)

		return v
	}
	rev := read()
	_, err := db.Exec(`INSERT INTO mihomo_rule_providers(config_id,name,behavior,format,mirror,url,interval) VALUES (?,'test','domain','text',0,'https://test',60)`, cfg)
	require.NoError(t, err)
	require.Equal(t, rev, read())

	_, err = db.Exec(`UPDATE mihomo_rule_providers SET mirror=1 WHERE config_id=?`, cfg)
	require.NoError(t, err)
	require.Greater(t, read(), rev)
	rev = read()
	tx, err := db.Begin()
	require.NoError(t, err)
	_, err = tx.Exec("UPDATE mihomo_rule_providers SET url='https://other'")
	require.NoError(t, err)
	require.NoError(t, tx.Rollback())
	require.Equal(t, rev, read())

	_, err = db.Exec("DELETE FROM subscription_configs WHERE id=?", cfg)
	require.NoError(t, err)
	require.Greater(t, read(), rev)
}
