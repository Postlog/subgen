//go:build integration

package users_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/sync/errgroup"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/repository/dbtest"
	"github.com/postlog/subgen/internal/repository/users"
)

func TestRepository_RecordSubscriptionClient(t *testing.T) {
	t.Parallel()
	db := dbtest.OpenDB(t)
	repo := users.New(db, "")
	_, err := db.Exec("INSERT INTO users(id,name,sub_id,created_at) VALUES(1,'alice','a',0),(2,'bob','b',0)")
	require.NoError(t, err)
	// Model an oversized history from before the cap and distinct fetch times.
	for i := 1; i <= 36; i++ {
		_, err := db.Exec(`INSERT INTO subscription_clients(user_id,kind,user_agent,hwid,config_id,revision,personal,fetched_at) VALUES(1,'mihomo','agent',?,0,0,0,?)`, fmt.Sprint(i), i)
		require.NoError(t, err)
	}

	ctx := t.Context()
	record := func(userID int64, kind entity.ConfigKind, hwid string) error {
		return repo.RecordSubscriptionClient(ctx, userID, kind, entity.SubscriptionClient{UserAgent: "agent", HWID: hwid})
	}
	require.NoError(t, record(2, entity.ConfigKindMihomo, "1"))
	require.NoError(t, record(1, "other", "1"))
	require.NoError(t, record(1, entity.ConfigKindMihomo, "1"))
	require.NoError(t, record(1, entity.ConfigKindMihomo, "new"))

	hist, err := repo.SubscriptionClients(ctx, 1)
	require.NoError(t, err)

	clients := hist.Clients

	var keys []string
	for _, c := range clients {
		keys = append(keys, c.HWID)
	}

	want := []string{"1", "new"}
	for i := 7; i <= 36; i++ {
		want = append(want, fmt.Sprint(i))
	}

	require.ElementsMatch(t, want, keys)

	// A failed insert must not commit the preceding eviction.
	_, err = db.Exec(`CREATE TRIGGER reject_test_client BEFORE INSERT ON subscription_clients
 WHEN NEW.hwid = 'fail' BEGIN SELECT RAISE(ABORT, 'fail'); END`)
	require.NoError(t, err)
	require.Error(t, record(1, entity.ConfigKindMihomo, "fail"))

	histAfter, err := repo.SubscriptionClients(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, clients, histAfter.Clients)

	// A burst can share the same millisecond. Refreshing the first pair makes
	// the second one the oldest, even when every timestamp is identical.
	for i := range 32 {
		require.NoError(t, record(1, entity.ConfigKindMihomo, fmt.Sprintf("burst-%02d", i)))
	}

	require.NoError(t, record(1, entity.ConfigKindMihomo, "burst-00"))

	_, err = db.Exec(`UPDATE subscription_clients SET fetched_at = 1 WHERE user_id = 1 AND kind = 'mihomo'`)
	require.NoError(t, err)
	require.NoError(t, record(1, entity.ConfigKindMihomo, "after-burst"))

	histAfter, err = repo.SubscriptionClients(ctx, 1)
	require.NoError(t, err)

	after := histAfter.Clients
	require.Len(t, after, 32)

	for _, c := range after {
		require.NotEqual(t, "burst-01", c.HWID)
	}

	var writes errgroup.Group
	for i := range 40 {
		writes.Go(func() error { return record(1, entity.ConfigKindMihomo, fmt.Sprintf("parallel-%d", i)) })
	}

	require.NoError(t, writes.Wait())

	hist, err = repo.SubscriptionClients(ctx, 1)
	require.NoError(t, err)
	require.Len(t, hist.Clients, 32)

	var otherScopes int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM subscription_clients WHERE user_id = 2 OR kind = 'other'`).Scan(&otherScopes))
	require.Equal(t, 2, otherScopes)
}
