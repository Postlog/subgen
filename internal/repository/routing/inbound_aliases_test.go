//go:build integration

package routing_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/mihomo"
	"github.com/postlog/subgen/internal/repository/configs"
	"github.com/postlog/subgen/internal/repository/dbtest"
	"github.com/postlog/subgen/internal/repository/nodes"
	"github.com/postlog/subgen/internal/repository/routing"
	"github.com/postlog/subgen/internal/repository/users"
)

func TestRepository_InboundAliases(t *testing.T) {
	t.Parallel()
	db := dbtest.OpenDB(t)
	r := routing.New(db)
	base := dbtest.SeedConfig(t, db)
	n := dbtest.SeedNode(t, nodes.New(db))
	u := &entity.User{Name: "alice", SubID: "alice-sub"}
	require.NoError(t, users.New(db, "test-secret").Create(t.Context(), u))
	custom, err := configs.New(db, r).CreateUserConfig(t.Context(), u.ID, entity.ConfigKindMihomo)
	require.NoError(t, err)
	for _, tc := range []struct {
		name    string
		config  int64
		aliases map[int64]string
		groups  []mihomo.GroupDraft
		want    error
	}{
		{"base name", base, map[int64]string{n.Smart.ID: "home"}, nil, nil},
		{"same name in personal config", custom, map[int64]string{n.Force.ID: "home"}, nil, nil},
		{"two aliases", custom, map[int64]string{n.Smart.ID: "home", n.Force.ID: "home"}, nil, mihomo.ErrAliasProxyConflict},
		{"fleet name used by another inbound", custom, map[int64]string{n.Smart.ID: "force"}, nil, mihomo.ErrAliasProxyConflict},
		{"group name", custom, map[int64]string{n.Smart.ID: "work"}, []mihomo.GroupDraft{dbtest.GroupWithInbound("work", n.Force.ID)}, mihomo.ErrAliasGroupConflict},
		{"built-in", custom, map[int64]string{n.Smart.ID: "DIRECT"}, nil, mihomo.ErrAliasReserved},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := r.SaveMihomoConfig(t.Context(), tc.config, mihomo.ConfigDraft{InboundAliases: tc.aliases, Groups: tc.groups})
			require.ErrorIs(t, err, tc.want)
		})
	}
}
