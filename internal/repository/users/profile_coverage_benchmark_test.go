//go:build integration

package users_test

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/repository"
	"github.com/postlog/subgen/internal/repository/users"
	"github.com/postlog/subgen/migrations"
)

// BenchmarkProfileCoverage exercises both sparse and dense fleets. It intentionally
// does not run ANALYZE: subgen does not require existing stores to have statistics.
func BenchmarkProfileCoverage(b *testing.B) {
	for _, assignments := range []int{20, 100} {
		b.Run(fmt.Sprintf("%d_per_user", assignments), func(b *testing.B) {
			db, err := repository.Open(b.Context(), filepath.Join(b.TempDir(), "subgen.db"))
			require.NoError(b, err)
			b.Cleanup(func() { _ = db.Close() })
			require.NoError(b, migrations.Apply(b.Context(), db))

			_, err = db.ExecContext(b.Context(), `
				INSERT INTO nodes(name,vpn_host,panel_base_url,panel_base_path,token,created_at)
					VALUES('node','host','panel','path','unused',0);
				WITH RECURSIVE seq(id) AS (VALUES(1) UNION ALL SELECT id+1 FROM seq WHERE id<500)
				INSERT INTO node_inbounds(node_id,name,inbound_port,kind)
					SELECT 1,printf('in-%03d',id),10000+id,
						CASE WHEN id%2=0 THEN 'vless' ELSE 'hysteria2' END FROM seq;
				WITH RECURSIVE seq(id) AS (VALUES(1) UNION ALL SELECT id+1 FROM seq WHERE id<10000)
				INSERT INTO users(name,sub_id,created_at)
					SELECT printf('user%05d',id),printf('testsub%09d',id),0 FROM seq;
				INSERT INTO subscription_configs(user_id,kind,created_at)
					SELECT id,'mihomo',0 FROM users WHERE id%5=0;`)
			require.NoError(b, err)

			_, err = db.ExecContext(b.Context(), `
				WITH RECURSIVE slots(slot) AS (SELECT 0 UNION ALL SELECT slot+1 FROM slots WHERE slot+1<?),
				pairs(uid,iid) AS (SELECT u.id,1+(u.id*7+slot*3)%499 FROM users u CROSS JOIN slots)
				INSERT INTO user_connections(user_id,inbound_id,created_at,vless_uuid)
				SELECT uid,iid,0,CASE
					WHEN iid%2=1 OR (iid+uid)%97=0 THEN ''
					WHEN (iid+uid)%7=0 THEN NULL
					ELSE '00000000-0000-4000-8000-000000000001'
				END FROM pairs`, assignments)
			require.NoError(b, err)

			repo := users.New(db, "test-secret")
			b.ReportAllocs()
			for b.Loop() {
				got, err := repo.ProfileCoverage(b.Context(), entity.ConfigKindMihomo)
				require.NoError(b, err)
				require.Equal(b, 8000, got.Total)
				require.Zero(b, got.Assigned[500])
			}
		})
	}
}
