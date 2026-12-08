//go:build integration

package nodes_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/repository/dbtest"
	"github.com/postlog/subgen/internal/repository/nodes"
	"github.com/postlog/subgen/internal/repository/users"
)

func TestRepository_GetByName(t *testing.T) {
	t.Parallel()

	db := dbtest.OpenDB(t)
	repo := nodes.New(db)
	seeded := dbtest.SeedNode(t, repo)

	got, err := repo.GetByName(t.Context(), "RU1")
	require.NoError(t, err)
	assert.Equal(t, seeded.NodeID, got.ID)
	assert.Len(t, got.Inbounds, 2)

	_, err = repo.GetByName(t.Context(), "missing")
	assert.ErrorIs(t, err, entity.ErrNodeNotFound)
}

func TestRepository_InboundUserCounts(t *testing.T) {
	t.Parallel()

	db := dbtest.OpenDB(t)
	nodesRepo := nodes.New(db)
	usersRepo := users.New(db, "secret")
	seeded := dbtest.SeedNode(t, nodesRepo)

	require.NoError(t, usersRepo.Create(t.Context(), &entity.User{
		Name:        "alice",
		SubID:       "sub-alice",
		Connections: []entity.Connection{{InboundID: seeded.Smart.ID}, {InboundID: seeded.Force.ID}},
	}))
	require.NoError(t, usersRepo.Create(t.Context(), &entity.User{
		Name:        "bob",
		SubID:       "sub-bob",
		Connections: []entity.Connection{{InboundID: seeded.Smart.ID}},
	}))

	counts, err := nodesRepo.InboundUserCounts(t.Context(), seeded.NodeID)
	require.NoError(t, err)
	assert.Equal(t, map[int64]int{
		seeded.Smart.ID: 2,
		seeded.Force.ID: 1,
	}, counts)
}
