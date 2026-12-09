//go:build integration

package routing_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/sync/errgroup"

	"github.com/postlog/subgen/internal/mihomo"
	"github.com/postlog/subgen/internal/repository/dbtest"
	"github.com/postlog/subgen/internal/repository/routing"
)

func TestRepository_SubscriptionProfile(t *testing.T) {
	t.Parallel()
	db := dbtest.OpenDB(t)
	repo := routing.New(db)
	cfg := dbtest.SeedConfig(t, db)
	_, err := db.Exec("INSERT INTO users(id,name,sub_id,created_at) VALUES(7,'alice','s',0)")
	require.NoError(t, err)

	draft := func(v int64) mihomo.ConfigDraft {
		title := fmt.Sprintf("Revision %d", v)
		return dbtest.Draft(nil, nil, nil, "# "+title, mihomo.Profile{Title: title})
	}
	// New anchors start at revision one. Save a draft for each subsequent revision.
	require.NoError(t, repo.SaveMihomoConfig(t.Context(), cfg, draft(2)))

	var concurrent errgroup.Group
	concurrent.Go(func() error {
		for v := int64(3); v <= 24; v++ {
			if err := repo.SaveMihomoConfig(t.Context(), cfg, draft(v)); err != nil {
				return err
			}
		}

		return nil
	})
	concurrent.Go(func() error {
		for range 24 {
			p, v, err := repo.SubscriptionProfile(t.Context(), 7)
			if err != nil {
				return err
			}

			expected := draft(v.Revision)
			if v.ID != cfg || p.Profile.Title != expected.Profile.Title || p.BaseYAML != expected.BaseYAML {
				return fmt.Errorf("inconsistent snapshot for revision %d: %q, %q", v.Revision, p.Profile.Title, p.BaseYAML)
			}
		}

		return nil
	})
	require.NoError(t, concurrent.Wait())
}
