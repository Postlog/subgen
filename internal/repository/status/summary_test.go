//go:build integration

package status_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/mihomo"
	"github.com/postlog/subgen/internal/repository/configs"
	"github.com/postlog/subgen/internal/repository/dbtest"
	"github.com/postlog/subgen/internal/repository/nodes"
	"github.com/postlog/subgen/internal/repository/routing"
	"github.com/postlog/subgen/internal/repository/status"
	"github.com/postlog/subgen/internal/repository/users"
)

func TestRepository_Summary(t *testing.T) {
	t.Parallel()

	t.Run("empty_fresh_db", func(t *testing.T) {
		t.Parallel()

		db := dbtest.OpenDB(t)
		repo := status.New(db)

		got, err := repo.Summary(t.Context())
		require.NoError(t, err)
		assert.Equal(t, 0, got.NodesCount)
		assert.Equal(t, 0, got.InboundsCount)
		assert.Equal(t, 0, got.UsersCount)
		assert.Equal(t, 0, got.CustomConfigsCount)
		assert.Equal(t, 0, got.MirroredProviders)
		assert.Equal(t, int64(1), got.MirrorCatalogRevision)
		assert.Equal(t, int64(0), got.BaseMihomoRevision)
		assert.Equal(t, "0026-group-member-default.sql", got.LastMigration)
	})

	t.Run("populated_store", func(t *testing.T) {
		t.Parallel()

		db := dbtest.OpenDB(t)
		nodesRepo := nodes.New(db)
		usersRepo := users.New(db, "test-secret")
		routingRepo := routing.New(db)
		configsRepo := configs.New(db, routingRepo)
		repo := status.New(db)

		seeded := dbtest.SeedNode(t, nodesRepo)

		u := &entity.User{
			Name:        "alice",
			SubID:       "sub-alice",
			Description: dbtest.Ptr("test user"),
			Connections: []entity.Connection{{InboundID: seeded.Smart.ID}},
		}
		require.NoError(t, usersRepo.Create(t.Context(), u))

		baseID, err := configsRepo.EnsureBaseConfigID(t.Context(), entity.ConfigKindMihomo)
		require.NoError(t, err)

		draft := dbtest.Draft(
			nil,
			nil,
			[]mihomo.RuleProvider{
				{
					Name:           "direct-list",
					Behavior:       "domain",
					Format:         "text",
					URL:            "https://example.com/list.txt",
					Interval:       3600,
					Mirror:         true,
					MirrorInterval: 3600,
				},
			},
			"",
			mihomo.Profile{Title: "subgen", Filename: "subgen.yaml", UpdateInterval: 24},
		)
		require.NoError(t, routingRepo.SaveMihomoConfig(t.Context(), baseID, draft))

		_, err = configsRepo.CreateUserConfig(t.Context(), u.ID, entity.ConfigKindMihomo)
		require.NoError(t, err)

		got, err := repo.Summary(t.Context())
		require.NoError(t, err)
		assert.Equal(t, 1, got.NodesCount)
		assert.Equal(t, 2, got.InboundsCount)
		assert.Equal(t, 1, got.UsersCount)
		assert.Equal(t, 1, got.CustomConfigsCount)
		assert.Equal(t, 2, got.MirroredProviders) // base + cloned custom
		assert.Greater(t, got.MirrorCatalogRevision, int64(1))
		assert.GreaterOrEqual(t, got.BaseMihomoRevision, int64(1))
		assert.Equal(t, "0026-group-member-default.sql", got.LastMigration)
	})
}
