//go:build integration

package configs_test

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

func TestRepository_ListConfigMeta(t *testing.T) {
	t.Parallel()

	db := dbtest.OpenDB(t)
	nodesRepo := nodes.New(db)
	usersRepo := users.New(db, "secret")
	routingRepo := routing.New(db)
	configsRepo := configs.New(db, routingRepo)

	base, customs, err := configsRepo.ListConfigMeta(t.Context(), entity.ConfigKindMihomo)
	require.NoError(t, err)
	assert.Nil(t, base)
	assert.Empty(t, customs)

	seeded := dbtest.SeedNode(t, nodesRepo)
	u := &entity.User{Name: "alice", SubID: "sub-alice", Connections: []entity.Connection{{InboundID: seeded.Smart.ID}}}
	require.NoError(t, usersRepo.Create(t.Context(), u))

	baseID, err := configsRepo.EnsureBaseConfigID(t.Context(), entity.ConfigKindMihomo)
	require.NoError(t, err)

	customID, err := configsRepo.CreateUserConfig(t.Context(), u.ID, entity.ConfigKindMihomo)
	require.NoError(t, err)

	base, customs, err = configsRepo.ListConfigMeta(t.Context(), entity.ConfigKindMihomo)
	require.NoError(t, err)
	require.NotNil(t, base)
	assert.Equal(t, baseID, base.ConfigID)
	require.Len(t, customs, 1)
	assert.Equal(t, customID, customs[0].ConfigID)
	assert.Equal(t, "alice", customs[0].UserName)
}
