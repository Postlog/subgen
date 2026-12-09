//go:build integration

package nodes_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/repository/dbtest"
	"github.com/postlog/subgen/internal/repository/nodes"
	"github.com/postlog/subgen/internal/service/fleet"
	nodesService "github.com/postlog/subgen/internal/service/nodes"
)

// A hysteria2 inbound's kind + creds round-trip through Create → Get / List, and an
// Update edits the creds in place keeping the id stable; a plain VLESS inbound stays
// kind=vless with no Hysteria2 settings.
func TestNodes_Hysteria2Inbound_RoundTrip(t *testing.T) {
	t.Parallel()

	repo := nodes.New(dbtest.OpenDB(t))

	hy := &entity.Hysteria2Settings{
		Password: "pw", Obfs: "salamander", ObfsPassword: "obfs",
		SNI: "ru1.example", Up: "50 Mbps", Down: "100 Mbps",
	}

	id, err := repo.Create(t.Context(), entity.Node{
		Name: "RU1", VPNHost: "ru1.example", PanelBaseURL: "https://ru1.example:2053", PanelBasePath: "/", Token: "tok",
		Inbounds: []entity.Inbound{
			{Name: "smart", Port: 12466, Kind: entity.InboundKindVLESS},
			{Name: "hy2-postlog", Port: 443, Kind: entity.InboundKindHysteria2, Hysteria2: hy},
		},
	})
	require.NoError(t, err)

	got, err := repo.Get(t.Context(), id)
	require.NoError(t, err)

	byName := map[string]entity.Inbound{}
	for _, in := range got.Inbounds {
		byName[in.Name] = in
	}

	// vless inbound: kind defaults, no hysteria2 settings.
	assert.Equal(t, entity.InboundKindVLESS, byName["smart"].Kind)
	assert.False(t, byName["smart"].IsHysteria2())
	assert.Nil(t, byName["smart"].Hysteria2)

	// hysteria2 inbound: kind + all creds round-trip.
	h := byName["hy2-postlog"]
	assert.True(t, h.IsHysteria2())
	require.NotNil(t, h.Hysteria2)
	assert.Equal(t, *hy, *h.Hysteria2)

	// List hydrates it too.
	list, err := repo.List(t.Context())
	require.NoError(t, err)
	require.Len(t, list, 1)

	var listed *entity.Inbound

	for i := range list[0].Inbounds {
		if list[0].Inbounds[i].Name == "hy2-postlog" {
			listed = &list[0].Inbounds[i]
		}
	}

	require.NotNil(t, listed)
	require.NotNil(t, listed.Hysteria2)
	assert.Equal(t, "pw", listed.Hysteria2.Password)

	// Update edits the password in place; the id stays stable (connections reference it).
	updated := *h.Hysteria2
	updated.Password = "pw2"
	require.NoError(t, repo.Update(t.Context(), id, entity.Node{
		Name: "RU1", VPNHost: "ru1.example", PanelBaseURL: "https://ru1.example:2053", PanelBasePath: "/",
		Inbounds: []entity.Inbound{
			{ID: byName["smart"].ID, Name: "smart", Port: 12466, Kind: entity.InboundKindVLESS},
			{ID: h.ID, Name: "hy2-postlog", Port: 443, Kind: entity.InboundKindHysteria2, Hysteria2: &updated},
		},
	}, false))

	got2, err := repo.Get(t.Context(), id)
	require.NoError(t, err)

	for _, in := range got2.Inbounds {
		if in.Name == "hy2-postlog" {
			require.NotNil(t, in.Hysteria2)
			assert.Equal(t, "pw2", in.Hysteria2.Password)
			assert.Equal(t, h.ID, in.ID)
		}
	}
}

// Exercise form-shaped updates through validation and the real SQLite transaction.
func TestNodes_EditHysteria2Passwords(t *testing.T) {
	t.Parallel()
	repo := nodes.New(dbtest.OpenDB(t))
	svc := nodesService.New(repo, nil, fleet.New(nil, repo, nil), nil)
	n := entity.Node{
		Name: "test", VPNHost: "test.example", PanelBaseURL: "https://panel.example", PanelBasePath: "/", Token: "token",
		Inbounds: []entity.Inbound{{
			Name: "hy2", Port: 443, Kind: entity.InboundKindHysteria2,
			Hysteria2: &entity.Hysteria2Settings{Password: "first", Obfs: "salamander", ObfsPassword: "second"},
		}},
	}
	id, err := repo.Create(t.Context(), n)
	require.NoError(t, err)
	saved, err := repo.Get(t.Context(), id)
	require.NoError(t, err)

	n = *saved
	n.Inbounds[0].Name = "renamed"

	for _, tc := range []struct {
		name, password, obfs, obfsPassword, wantPassword, wantObfsPassword string
		wantErr                                                            error
	}{
		{"keep_both", "", "salamander", "", "first", "second", nil},
		{"rotate_password", "third", "salamander", "", "third", "second", nil},
		{"rotate_obfs_password", "", "salamander", "fourth", "third", "fourth", nil},
		{"disable_obfs", "", "", "", "third", "", nil},
		{"keep_obfs_disabled", "", "", "", "third", "", nil},
		{"enable_without_password", "", "salamander", "", "third", "", entity.ErrValidationHysteria2Obfs},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n.Inbounds[0].Hysteria2 = &entity.Hysteria2Settings{Password: tc.password, Obfs: tc.obfs, ObfsPassword: tc.obfsPassword}
			_, err := svc.Save(t.Context(), n)
			require.ErrorIs(t, err, tc.wantErr)
			got, err := repo.Get(t.Context(), id)
			require.NoError(t, err)
			require.Len(t, got.Inbounds, 1)
			settings := got.Inbounds[0].Hysteria2
			require.NotNil(t, settings)
			assert.Equal(t, tc.wantPassword, settings.Password)
			assert.Equal(t, tc.wantObfsPassword, settings.ObfsPassword)
		})
	}
}
