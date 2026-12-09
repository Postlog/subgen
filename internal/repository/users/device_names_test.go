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

func TestRepository_DeviceNames(t *testing.T) {
	t.Parallel()
	db := dbtest.OpenDB(t)
	repo := users.New(db, "")
	ctx := t.Context()
	_, err := db.Exec("INSERT INTO users(id,name,sub_id,created_at) VALUES(1,'alice','a',0),(2,'bob','b',0)")
	require.NoError(t, err)

	const kind = entity.ConfigKindMihomo

	device := entity.DeviceName{HWID: "serial", Name: "Tablet"}

	for _, user := range []int64{1, 2} {
		for _, ua := range []string{"old", "new"} {
			require.NoError(t, repo.RecordSubscriptionClient(ctx, user, kind, entity.SubscriptionClient{UserAgent: ua, HWID: device.HWID}))
		}
	}

	names, _, err := repo.ListDeviceNames(ctx, 1, 1)
	require.NoError(t, err)
	require.Empty(t, names)
	require.NoError(t, repo.SaveDeviceName(ctx, 1, device))

	for _, user := range []int64{1, 2} {
		hist, err := repo.SubscriptionClients(ctx, user)
		require.NoError(t, err)

		rows := hist.Clients
		require.Len(t, rows, 2)

		for _, row := range rows {
			if user == 1 {
				require.Equal(t, device.Name, row.DeviceName)
			} else {
				require.Empty(t, row.DeviceName)
			}
		}
	}

	for i := range 36 {
		d := entity.DeviceName{HWID: fmt.Sprintf("id-%02d", i), Name: device.Name}
		require.NoError(t, repo.RecordSubscriptionClient(ctx, 1, kind, entity.SubscriptionClient{HWID: d.HWID}))
		require.NoError(t, repo.SaveDeviceName(ctx, 1, d))
	}

	first, more, err := repo.ListDeviceNames(ctx, 1, 1)
	require.NoError(t, err)
	require.True(t, more)
	require.Len(t, first, 20)

	second, more, err := repo.ListDeviceNames(ctx, 1, 2)
	require.NoError(t, err)
	require.False(t, more)
	require.Len(t, second, 17)
	require.Equal(t, "id-20", second[0].HWID)
	require.Equal(t, device, second[16])
	require.NoError(t, repo.ClearSubscriptionClients(ctx, 1, kind))

	device.Name = "Offline tablet"
	require.NoError(t, repo.SaveDeviceName(ctx, 1, device))
	require.NoError(t, repo.RecordSubscriptionClient(ctx, 1, kind, entity.SubscriptionClient{HWID: device.HWID}))
	hist, err := repo.SubscriptionClients(ctx, 1)
	require.NoError(t, err)

	clients := hist.Clients
	require.Len(t, clients, 1)
	require.Equal(t, device.Name, clients[0].DeviceName)
	require.NoError(t, repo.DeleteDeviceName(ctx, 1, device.HWID))
	hist, err = repo.SubscriptionClients(ctx, 1)
	require.NoError(t, err)

	clients = hist.Clients
	require.Len(t, clients, 1)
	require.Empty(t, clients[0].DeviceName)

	var concurrent errgroup.Group
	concurrent.Go(func() error { return repo.ClearSubscriptionClients(ctx, 1, kind) })
	concurrent.Go(func() error {
		err := repo.SaveDeviceName(ctx, 1, device)
		if err == entity.ErrDeviceNotObserved {
			return nil
		}

		return err
	})
	require.NoError(t, concurrent.Wait())
	require.NoError(t, repo.DeleteDeviceName(ctx, 1, device.HWID))
	require.ErrorIs(t, repo.SaveDeviceName(ctx, 1, device), entity.ErrDeviceNotObserved)
	require.NoError(t, repo.Delete(ctx, 1))
	names, _, err = repo.ListDeviceNames(ctx, 1, 1)
	require.NoError(t, err)
	require.Empty(t, names)
}
