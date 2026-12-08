//go:build integration

package users_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/repository/configs"
	"github.com/postlog/subgen/internal/repository/dbtest"
	"github.com/postlog/subgen/internal/repository/nodes"
	"github.com/postlog/subgen/internal/repository/routing"
	"github.com/postlog/subgen/internal/repository/users"
)

func TestRepository_GetByName_And_HasCustomConfig(t *testing.T) {
	t.Parallel()

	db := dbtest.OpenDB(t)
	nodesRepo := nodes.New(db)
	usersRepo := users.New(db, "secret")
	routingRepo := routing.New(db)
	configsRepo := configs.New(db, routingRepo)

	seeded := dbtest.SeedNode(t, nodesRepo)
	u := &entity.User{
		Name:        "alice",
		SubID:       "sub-alice",
		Connections: []entity.Connection{{InboundID: seeded.Smart.ID}},
	}
	require.NoError(t, usersRepo.Create(t.Context(), u))

	got, err := usersRepo.GetByName(t.Context(), "alice")
	require.NoError(t, err)
	assert.Equal(t, u.ID, got.ID)
	assert.False(t, got.HasCustomConfig)

	_, err = configsRepo.EnsureBaseConfigID(t.Context(), entity.ConfigKindMihomo)
	require.NoError(t, err)
	_, err = configsRepo.CreateUserConfig(t.Context(), u.ID, entity.ConfigKindMihomo)
	require.NoError(t, err)

	got, err = usersRepo.GetByName(t.Context(), "alice")
	require.NoError(t, err)
	assert.True(t, got.HasCustomConfig)

	page, err := usersRepo.ListPage(t.Context(), entity.UserListParams{Limit: 10, Offset: 0})
	require.NoError(t, err)
	require.Len(t, page.Users, 1)
	assert.True(t, page.Users[0].HasCustomConfig)

	_, err = usersRepo.GetByName(t.Context(), "nobody")
	assert.ErrorIs(t, err, entity.ErrUserNotFound)
}
