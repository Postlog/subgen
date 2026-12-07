//go:build integration

package routing_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/mihomo"
	"github.com/postlog/subgen/internal/repository/configs"
	"github.com/postlog/subgen/internal/repository/dbtest"
	"github.com/postlog/subgen/internal/repository/routing"
)

func TestRepository_SubscriptionProfiles(t *testing.T) {
	t.Parallel()
	db := dbtest.OpenDB(t)
	repo := routing.New(db)
	cfgs := configs.New(db, repo)
	ctx := t.Context()

	baseID := dbtest.SeedConfig(t, db)
	_, err := db.Exec("INSERT INTO users(id,name,sub_id,created_at) VALUES(1,'alice','a',0),(2,'bob','b',0),(3,'carol','c',0)")
	require.NoError(t, err)

	baseGroups := []mihomo.GroupDraft{{Name: "BaseGroup", Type: mihomo.GroupSelect, Members: []mihomo.RefDraft{{Kind: mihomo.PolicyDirect}}}}
	customGroups := []mihomo.GroupDraft{{Name: "BobGroup", Type: mihomo.GroupSelect, Members: []mihomo.RefDraft{{Kind: mihomo.PolicyReject}}}}

	require.NoError(t, repo.SaveMihomoConfig(ctx, baseID, dbtest.Draft(nil, baseGroups, nil, "mode: rule\n", mihomo.Profile{Title: "Base"})))

	customID, err := cfgs.CreateUserConfig(ctx, 2, entity.ConfigKindMihomo)
	require.NoError(t, err)
	require.NoError(t, repo.SaveMihomoConfig(ctx, customID, dbtest.Draft(nil, customGroups, nil, "mode: global\n", mihomo.Profile{Title: "Bob"})))

	profiles, versions, err := repo.SubscriptionProfiles(ctx, []int64{1, 2, 3})
	require.NoError(t, err)

	// Shared base is loaded once alongside the single custom override, with isolated group members.
	assert.Len(t, profiles, 2)
	assert.Equal(t, "Base", profiles[baseID].Profile.Title)
	assert.Equal(t, "Bob", profiles[customID].Profile.Title)
	require.Len(t, profiles[baseID].Groups, 1)
	assert.Equal(t, []mihomo.PolicyRef{{Kind: mihomo.PolicyDirect}}, profiles[baseID].Groups[0].Members)
	require.Len(t, profiles[customID].Groups, 1)
	assert.Equal(t, []mihomo.PolicyRef{{Kind: mihomo.PolicyReject}}, profiles[customID].Groups[0].Members)

	assert.Equal(t, entity.ConfigVersion{ID: baseID, Revision: 2}, versions[1])
	assert.Equal(t, entity.ConfigVersion{ID: customID, Revision: 2, Personal: true}, versions[2])
	assert.Equal(t, entity.ConfigVersion{ID: baseID, Revision: 2}, versions[3])

	// Missing user in SubscriptionProfile maps to entity.ErrUserNotFound (not raw sql.ErrNoRows).
	_, _, err = repo.SubscriptionProfile(ctx, 999)
	require.ErrorIs(t, err, entity.ErrUserNotFound)

	emptyProfiles, emptyVersions, err := repo.SubscriptionProfiles(ctx, nil)
	require.NoError(t, err)
	assert.Empty(t, emptyProfiles)
	assert.Empty(t, emptyVersions)

	// An unconfigured DB (configID == 0) resolves cleanly to an empty zero profile.
	freshDB := dbtest.OpenDB(t)
	freshRepo := routing.New(freshDB)
	_, err = freshDB.Exec("INSERT INTO users(id,name,sub_id,created_at) VALUES(1,'alice','a',0)")
	require.NoError(t, err)

	zeroProfiles, zeroVersions, err := freshRepo.SubscriptionProfiles(ctx, []int64{1})
	require.NoError(t, err)
	assert.Equal(t, entity.ConfigVersion{}, zeroVersions[1])
	assert.Equal(t, mihomo.SubscriptionProfile{}, zeroProfiles[0])
}
