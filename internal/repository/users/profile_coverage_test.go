//go:build integration

package users_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/repository/dbtest"
	"github.com/postlog/subgen/internal/repository/nodes"
	"github.com/postlog/subgen/internal/repository/users"
)

// Exercise scope, legacy and pending credentials against the migrated SQLite schema.
func TestRepository_ProfileCoverage(t *testing.T) {
	t.Parallel()
	db := dbtest.OpenDB(t)
	ctx := t.Context()
	nr := nodes.New(db)
	seed := dbtest.SeedNode(t, nr)
	r := users.New(db, "test-secret")
	check := func(total, vless, hy2 int) {
		t.Helper()
		c, err := r.ProfileCoverage(ctx, entity.ConfigKindMihomo)
		require.NoError(t, err)
		require.Equal(t, total, c.Total)
		require.Equal(t, vless, c.Assigned[seed.Smart.ID])
		require.Equal(t, hy2, c.Assigned[seed.Force.ID])
	}
	_, err := db.ExecContext(ctx, "UPDATE node_inbounds SET kind='hysteria2' WHERE id=?", seed.Force.ID)
	require.NoError(t, err)
	check(0, 0, 0)
	create := func(name string) int64 {
		u := &entity.User{Name: name, SubID: name, Connections: []entity.Connection{{InboundID: seed.Smart.ID}}}
		require.NoError(t, r.Create(ctx, u))
		return u.ID
	}
	legacy := create("legacy")
	pending := create("pending")
	custom := create("custom")
	_, err = db.ExecContext(ctx, "UPDATE user_connections SET vless_uuid=NULL WHERE user_id=?", legacy)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, "INSERT INTO subscription_configs(user_id,kind,created_at) VALUES(?,'mihomo',0),(?,'other',0),(NULL,'mihomo',0)", custom, legacy)
	require.NoError(t, err)
	check(2, 1, 0)
	grant := func(want int64) {
		n, err := r.GrantHysteria(ctx, entity.ConfigKindMihomo, seed.Force.ID)
		require.NoError(t, err)
		require.Equal(t, want, n)
	}
	grant(2)
	grant(0)
	_, err = db.ExecContext(ctx, "UPDATE user_connections SET vless_uuid='' WHERE inbound_id=?", seed.Force.ID)
	require.NoError(t, err)
	check(2, 1, 2)
	target, err := nr.GrantTarget(ctx, seed.Smart.ID)
	require.NoError(t, err)
	recipients, err := r.GrantRecipients(ctx, entity.ConfigKindMihomo, target, 0, 33)
	require.NoError(t, err)
	require.Equal(t, []entity.GrantRecipient{{ID: pending, Name: "pending", SubID: "pending"}}, recipients)
	require.NoError(t, r.AcknowledgeGrants(ctx, seed.Smart.ID, "", []entity.GrantCredential{{UserID: pending, UUID: uuid.New()}}))
	check(2, 2, 2)
	u, err := r.Get(ctx, custom)
	require.NoError(t, err)
	require.Len(t, u.Connections, 1)
}
