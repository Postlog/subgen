//go:build integration

package users_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/repository/configs"
	"github.com/postlog/subgen/internal/repository/dbtest"
	"github.com/postlog/subgen/internal/repository/routing"
	"github.com/postlog/subgen/internal/repository/users"
)

func TestRepository_SubscriptionClientDeliveries(t *testing.T) {
	t.Parallel()
	db := dbtest.OpenDB(t)
	repo := users.New(db, "")
	baseID := dbtest.SeedConfig(t, db)
	cfgs := configs.New(db, routing.New(db))
	ctx := t.Context()

	_, err := db.Exec("INSERT INTO users(id,name,sub_id,created_at) VALUES(1,'alice','sub-a',0),(2,'bob','sub-b',0)")
	require.NoError(t, err)

	customID, err := cfgs.CreateUserConfig(ctx, 2, entity.ConfigKindMihomo)
	require.NoError(t, err)

	d1 := []byte("0123456789abcdef0123456789abcdef")
	d2 := []byte("fedcba9876543210fedcba9876543210")

	require.NoError(t, repo.RecordSubscriptionClient(ctx, 1, entity.ConfigKindMihomo, entity.SubscriptionClient{
		UserAgent: "ua1", HWID: "h1", Version: entity.ConfigVersion{ID: baseID, Revision: 1}, DeliveredDigest: d1, FetchedAt: 1500,
	}))
	require.NoError(t, repo.RecordSubscriptionClient(ctx, 1, entity.ConfigKindMihomo, entity.SubscriptionClient{
		UserAgent: "ua2", HWID: "h2", Version: entity.ConfigVersion{ID: baseID, Revision: 1},
	}))
	require.NoError(t, repo.RecordSubscriptionClient(ctx, 2, entity.ConfigKindMihomo, entity.SubscriptionClient{
		UserAgent: "ua3", HWID: "h3", Version: entity.ConfigVersion{ID: customID, Revision: 1, Personal: true}, DeliveredDigest: d2,
	}))

	// SubscriptionClients returns owner metadata and stored digests.
	hist, err := repo.SubscriptionClients(ctx, 1)
	require.NoError(t, err)
	assert.Equal(t, "alice", hist.UserName)
	assert.Equal(t, "sub-a", hist.SubID)
	assert.Equal(t, entity.ConfigVersion{ID: baseID, Revision: 1}, hist.Target)
	require.Len(t, hist.Clients, 2)
	assert.Equal(t, d1, hist.Clients[0].DeliveredDigest)
	assert.Nil(t, hist.Clients[1].DeliveredDigest)

	// Batch deliveries returns every requested user's observations and targets.
	deliveries, err := repo.SubscriptionClientDeliveries(ctx, entity.ConfigKindMihomo, []int64{1, 2})
	require.NoError(t, err)
	require.Len(t, deliveries, 3)

	assert.ElementsMatch(t, []entity.SubscriptionClientDelivery{
		{UserID: 1, Version: entity.ConfigVersion{ID: baseID, Revision: 1}, Target: entity.ConfigVersion{ID: baseID, Revision: 1}, DeliveredDigest: d1},
		{UserID: 1, Version: entity.ConfigVersion{ID: baseID, Revision: 1}, Target: entity.ConfigVersion{ID: baseID, Revision: 1}},
		{UserID: 2, Version: entity.ConfigVersion{ID: customID, Revision: 1, Personal: true}, Target: entity.ConfigVersion{ID: customID, Revision: 1, Personal: true}, DeliveredDigest: d2},
	}, deliveries)

	// Re-recording the same pair with a newer timestamp updates delivered_digest in place.
	require.NoError(t, repo.RecordSubscriptionClient(ctx, 1, entity.ConfigKindMihomo, entity.SubscriptionClient{
		UserAgent: "ua1", HWID: "h1", Version: entity.ConfigVersion{ID: baseID, Revision: 1}, DeliveredDigest: d2, FetchedAt: 2000,
	}))
	hist, err = repo.SubscriptionClients(ctx, 1)
	require.NoError(t, err)
	assert.Equal(t, d2, hist.Clients[0].DeliveredDigest)

	// An older overlapping fetch must not overwrite a newer recorded digest.
	require.NoError(t, repo.RecordSubscriptionClient(ctx, 1, entity.ConfigKindMihomo, entity.SubscriptionClient{
		UserAgent: "ua1", HWID: "h1", Version: entity.ConfigVersion{ID: baseID, Revision: 1}, DeliveredDigest: d1, FetchedAt: 1000,
	}))
	hist, err = repo.SubscriptionClients(ctx, 1)
	require.NoError(t, err)
	assert.Equal(t, d2, hist.Clients[0].DeliveredDigest)

	// Other config kinds and empty userIDs are filtered out cleanly.
	require.NoError(t, repo.RecordSubscriptionClient(ctx, 1, "other", entity.SubscriptionClient{
		UserAgent: "ua-other", HWID: "h-other", DeliveredDigest: d1,
	}))
	otherKind, err := repo.SubscriptionClientDeliveries(ctx, entity.ConfigKindMihomo, []int64{1})
	require.NoError(t, err)
	assert.Len(t, otherKind, 2)

	none, err := repo.SubscriptionClientDeliveries(ctx, entity.ConfigKindMihomo, nil)
	require.NoError(t, err)
	assert.Empty(t, none)
}
