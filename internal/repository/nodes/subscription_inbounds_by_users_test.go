//go:build integration

package nodes_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/repository/dbtest"
	"github.com/postlog/subgen/internal/repository/nodes"
	"github.com/postlog/subgen/internal/repository/users"
)

func TestRepository_SubscriptionInboundsByUsers(t *testing.T) {
	t.Parallel()
	db := dbtest.OpenDB(t)
	nodesRepo := nodes.New(db)
	usersRepo := users.New(db, "secret")
	ctx := t.Context()

	seed := dbtest.SeedNode(t, nodesRepo)

	u1 := &entity.User{Name: "alice", SubID: "sub-a", Connections: []entity.Connection{{InboundID: seed.Smart.ID}, {InboundID: seed.Force.ID}}}
	u2 := &entity.User{Name: "bob", SubID: "sub-b", Connections: []entity.Connection{{InboundID: seed.Force.ID}}}

	require.NoError(t, usersRepo.Create(ctx, u1))
	require.NoError(t, usersRepo.Create(ctx, u2))

	uid1 := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	uid2 := uuid.MustParse("22222222-2222-2222-2222-222222222222")

	require.NoError(t, usersRepo.SetVLESSCredentials(ctx, u1.ID, []int64{seed.Smart.ID, seed.Force.ID}, uid1, "xtls-rprx-vision"))
	require.NoError(t, usersRepo.SetVLESSCredentials(ctx, u2.ID, []int64{seed.Force.ID}, uid2, ""))

	batch, err := nodesRepo.SubscriptionInboundsByUsers(ctx, []int64{u1.ID, u2.ID})
	require.NoError(t, err)

	for _, id := range []int64{u1.ID, u2.ID} {
		single, err := nodesRepo.SubscriptionInbounds(ctx, id)
		require.NoError(t, err)
		require.Len(t, batch[id], len(single))

		for i := range single {
			// Batch reads intentionally omit panel API credentials while matching every proxy field.
			assert.Empty(t, batch[id][i].Target)
			single[i].Target = entity.PanelTarget{}
			assert.Equal(t, single[i], batch[id][i])
		}
	}

	empty, err := nodesRepo.SubscriptionInboundsByUsers(ctx, nil)
	require.NoError(t, err)
	assert.Empty(t, empty)
}
