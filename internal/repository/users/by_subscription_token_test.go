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
	got, err := repo.BySubscriptionToken(ctx, token.Make("first", "old-sub"))
	require.NoError(t, err)
	require.Nil(t, got) // Existing row awaiting manual backfill.

	u := &entity.User{Name: "new", SubID: "new-sub"}
	require.NoError(t, repo.Create(ctx, u))
	currentToken := token.Make("first", u.SubID)
	got, err = repo.BySubscriptionToken(ctx, currentToken)
	require.NoError(t, err)
	require.NotNil(t, got)
	require.Equal(t, u.ID, got.ID)

	rotated := users.New(db, "second")
	for _, value := range []string{currentToken, token.Make("second", u.SubID)} {
		got, err = rotated.BySubscriptionToken(ctx, value)
		require.NoError(t, err)
		require.Nil(t, got)
	}

	require.NoError(t, repo.Delete(ctx, u.ID))
	got, err = repo.BySubscriptionToken(ctx, currentToken)
	require.NoError(t, err)
	require.Nil(t, got)
}
