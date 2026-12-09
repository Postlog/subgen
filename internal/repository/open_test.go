//go:build integration

// Package repository_test exercises SQLite connections and explicit schema migrations.
//
// Run: go test -tags integration ./internal/repository/...
package repository_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/postlog/subgen/internal/repository"
	"github.com/postlog/subgen/internal/repository/dbtest"
	"github.com/postlog/subgen/internal/repository/nodes"
	"github.com/postlog/subgen/internal/repository/routing"
	"github.com/postlog/subgen/internal/repository/users"
	"github.com/postlog/subgen/migrations"
)

func TestOpen(t *testing.T) {
	t.Parallel()

	t.Run("fresh.repos_empty", func(t *testing.T) {
		t.Parallel()
		db := dbtest.OpenDB(t)

		// Every read works against the applied schema and a fresh store yields nothing.
		nodesList, err := nodes.New(db).List(t.Context())
		require.NoError(t, err)
		assert.Empty(t, nodesList)

		usersList, err := users.New(db, "test-secret").List(t.Context())
		require.NoError(t, err)
		assert.Empty(t, usersList)

		subIDs, err := users.New(db, "test-secret").BySubscriptionToken(t.Context(), "absent")
		require.NoError(t, err)
		assert.Empty(t, subIDs)

		rt := routing.New(db)

		rules, err := rt.Rules(t.Context(), 0)
		require.NoError(t, err)
		assert.Empty(t, rules)

		groups, err := rt.ProxyGroups(t.Context(), 0)
		require.NoError(t, err)
		assert.Empty(t, groups)

		providers, err := rt.RuleProviders(t.Context(), 0)
		require.NoError(t, err)
		assert.Empty(t, providers)

		base, err := rt.Setting(t.Context(), 0, "base_yaml")
		require.NoError(t, err)
		assert.Empty(t, base)
	})

	t.Run("migrations.recorded", func(t *testing.T) {
		t.Parallel()
		// The runner records each applied migration in schema_migrations, so a migrated store
		// has at least the baseline ("0001-init.sql") tracked.
		db := dbtest.OpenDB(t)

		var n int
		require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE name = '0001-init.sql'`).Scan(&n))
		assert.Equal(t, 1, n)
	})

	t.Run("migrations.existing_inbound_names", func(t *testing.T) {
		t.Parallel()
		db := dbtest.OpenDB(t)
		// RU1 already owns an inbound named like the final label of row 1.
		_, err := db.Exec(`DROP INDEX idx_node_inbounds_name;
			DELETE FROM schema_migrations WHERE name='0006-unique-inbound-names.sql';
			INSERT INTO nodes VALUES (1,'RU1','host','url','/','token',0),(2,'🇷🇺 RU2','host','url','/','token',0);
			INSERT INTO node_inbounds(id,node_id,name,inbound_port) VALUES
			    (1,1,'smart',443),(2,2,'smart',443),(3,1,'RU1-smart',8443);
			INSERT INTO users(name,sub_id,created_at) VALUES ('test','sub',0);
			INSERT INTO user_connections(user_id,inbound_id,created_at) VALUES (1,2,0);`)
		require.NoError(t, err)
		require.NoError(t, migrations.Apply(t.Context(), db))

		var label string
		require.NoError(t, db.QueryRow(`SELECT name FROM user_connections JOIN node_inbounds ON node_inbounds.id=inbound_id`).Scan(&label))
		assert.Equal(t, "🇷🇺 RU2-smart", label)

		var original string
		require.NoError(t, db.QueryRow(`SELECT name FROM node_inbounds WHERE id=1`).Scan(&original))
		assert.Equal(t, "RU1-smart", original)
		require.NoError(t, db.QueryRow(`SELECT name FROM node_inbounds WHERE id=3`).Scan(&original))
		assert.Equal(t, "RU1-RU1-smart", original)

		_, err = db.Exec(`UPDATE node_inbounds SET name='RU1-smart' WHERE id=2`)
		require.Error(t, err)
	})

	t.Run("foreign_keys.on", func(t *testing.T) {
		t.Parallel()
		db := dbtest.OpenDB(t)

		// A user_connections row referencing a non-existent inbound violates the FK to
		// node_inbounds. With foreign_keys ON the engine rejects it; with the pragma off
		// this would silently insert.
		_, err := db.Exec(`INSERT INTO user_connections(user_id,inbound_id,created_at) VALUES(1,999,0)`)
		require.Error(t, err)
		assert.ErrorContains(t, err, "FOREIGN KEY")
	})

	t.Run("idempotent.reopen_same_file", func(t *testing.T) {
		t.Parallel()
		path := t.TempDir() + "/subgen.db"

		db1, err := repository.Open(t.Context(), path)
		require.NoError(t, err)

		var tables int
		require.NoError(t, db1.QueryRow("SELECT count(*) FROM sqlite_schema WHERE type='table'").Scan(&tables))
		require.Zero(t, tables, "opening SQLite must leave schema creation to the migration step")
		require.NoError(t, migrations.Apply(t.Context(), db1))

		_, err = db1.Exec(`INSERT INTO subscription_configs(id,user_id,kind,created_at) VALUES(1,NULL,'mihomo',0)`)
		require.NoError(t, err)
		_, err = db1.Exec(`INSERT INTO mihomo_settings(config_id,key,value) VALUES(1,'base_yaml','hello')`)
		require.NoError(t, err)
		require.NoError(t, db1.Close())

		db2, err := repository.Open(t.Context(), path)
		require.NoError(t, err)
		t.Cleanup(func() { _ = db2.Close() })
		require.NoError(t, migrations.Apply(t.Context(), db2))

		var got string
		require.NoError(t, db2.QueryRow(`SELECT value FROM mihomo_settings WHERE config_id=1 AND key='base_yaml'`).Scan(&got))
		assert.Equal(t, "hello", got)
	})
}
