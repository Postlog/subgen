//go:build integration

package routing_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/postlog/subgen/internal/mihomo"
	"github.com/postlog/subgen/internal/repository/dbtest"
	"github.com/postlog/subgen/internal/repository/routing"
)

// Profile reads a config's subscription-profile row (title, filename, update interval),
// scoped by config id. The row is written through SaveMihomoConfig (the single writer);
// a config with no row yet returns a zero Profile (sql.ErrNoRows swallowed) so the
// caller can substitute defaults.
func TestRepository_Profile(t *testing.T) {
	tt := []struct {
		name string

		set  bool // write a profile first (via SaveMihomoConfig)
		want mihomo.Profile
	}{
		{
			name: "missing.returns_zero",
			set:  false,
			want: mihomo.Profile{}, // sql.ErrNoRows swallowed into the zero value
		},
		{
			name: "present.returns_values",
			set:  true,
			want: mihomo.Profile{Title: "My VPN", Filename: "vpn.yaml", UpdateInterval: 6, ProxiesInterval: 1800},
		},
	}

	t.Parallel()

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			db := dbtest.OpenDB(t)
			repo := routing.New(db)
			cfg := dbtest.SeedConfig(t, db)

			if tc.set {
				require.NoError(t, repo.SaveMihomoConfig(t.Context(), cfg, dbtest.Draft(nil, nil, nil, "", tc.want)))
			}

			got, err := repo.Profile(t.Context(), cfg)
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestRepository_ProfileTitles(t *testing.T) {
	t.Parallel()
	db := dbtest.OpenDB(t)
	_, err := db.Exec(`INSERT INTO users(id,name,sub_id,created_at) VALUES (10,'a','a',0),(20,'b','b',0),(30,'c','c',0);
      INSERT INTO subscription_configs(id,user_id,kind,created_at) VALUES (1,NULL,'mihomo',0),(2,10,'mihomo',0),(3,20,'mihomo',0),(4,30,'mihomo',0);
      INSERT INTO mihomo_profile(config_id,title,filename,update_interval) VALUES (1,'base','',0),(3,'custom','',0),(4,'other page','',0)`)
	require.NoError(t, err)
	got, err := routing.New(db).ProfileTitles(t.Context(), "mihomo", []int64{10, 20, 40})
	require.NoError(t, err)
	require.Equal(t, map[int64]string{0: "base", 10: "", 20: "custom"}, got)
}
