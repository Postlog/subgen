//go:build integration

package users_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/repository/dbtest"
	"github.com/postlog/subgen/internal/repository/users"
	"github.com/postlog/subgen/internal/token"
)

func TestRepository_BySubscriptionToken(t *testing.T) {
	t.Parallel()
	db := dbtest.OpenDB(t)
	ctx := t.Context()
	repo := users.New(db, "first")
	_, err := db.Exec("INSERT INTO users(name,sub_id,created_at) VALUES ('old','old-sub',0)")
	require.NoError(t, err)
	require.NoError(t, repo.ReindexSubscriptions(ctx))
	oldToken := token.Make("first", "old-sub")
	old, err := repo.BySubscriptionToken(ctx, oldToken)
	require.NoError(t, err)
	require.Equal(t, "old", old.Name)

	u := &entity.User{Name: "new", SubID: "new-sub"}
	require.NoError(t, repo.Create(ctx, u))
	got, err := repo.BySubscriptionToken(ctx, token.Make("first", u.SubID))
	require.NoError(t, err)
	require.Equal(t, u.ID, got.ID)
	require.NoError(t, repo.Delete(ctx, u.ID))
	got, err = repo.BySubscriptionToken(ctx, token.Make("first", u.SubID))
	require.NoError(t, err)
	require.Nil(t, got)

	rotated := users.New(db, "second")
	require.NoError(t, rotated.ReindexSubscriptions(ctx))
	got, err = rotated.BySubscriptionToken(ctx, oldToken)
	require.NoError(t, err)
	require.Nil(t, got)
	got, err = rotated.BySubscriptionToken(ctx, token.Make("second", "old-sub"))
	require.NoError(t, err)
	require.Equal(t, old, got)
}
