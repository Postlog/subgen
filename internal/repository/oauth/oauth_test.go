//go:build integration

package oauth_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/repository/dbtest"
	"github.com/postlog/subgen/internal/repository/oauth"
)

func TestRepository_CreateClient_And_GetClient(t *testing.T) {
	t.Parallel()

	t.Run("create_and_fetch", func(t *testing.T) {
		t.Parallel()

		repo := oauth.New(dbtest.OpenDB(t))
		now := int64(1_700_000_000)

		client := entity.OAuthClient{
			ClientID:                "cid-1",
			ClientSecretHash:        "hash-1",
			ClientName:              "Claude Code",
			RedirectURIs:            []string{"http://127.0.0.1:8080/cb"},
			TokenEndpointAuthMethod: "none",
			CreatedAt:               now,
		}
		require.NoError(t, repo.CreateClient(t.Context(), client, now))

		got, err := repo.GetClient(t.Context(), "cid-1")
		require.NoError(t, err)
		assert.Equal(t, client.ClientID, got.ClientID)
		assert.Equal(t, client.ClientSecretHash, got.ClientSecretHash)
		assert.Equal(t, client.ClientName, got.ClientName)
		assert.Equal(t, client.RedirectURIs, got.RedirectURIs)
		assert.Equal(t, client.TokenEndpointAuthMethod, got.TokenEndpointAuthMethod)
	})

	t.Run("missing_client", func(t *testing.T) {
		t.Parallel()

		repo := oauth.New(dbtest.OpenDB(t))

		_, err := repo.GetClient(t.Context(), "unknown")
		assert.ErrorIs(t, err, entity.ErrOAuthInvalidClient)
	})

	t.Run("duplicate_client_id", func(t *testing.T) {
		t.Parallel()

		repo := oauth.New(dbtest.OpenDB(t))
		now := int64(1_700_000_000)
		c := entity.OAuthClient{
			ClientID:                "dup",
			RedirectURIs:            []string{"https://example.com/cb"},
			TokenEndpointAuthMethod: "none",
			CreatedAt:               now,
		}
		require.NoError(t, repo.CreateClient(t.Context(), c, now))
		assert.ErrorIs(t, repo.CreateClient(t.Context(), c, now), entity.ErrOAuthInvalidClient)
	})

	t.Run("prunes_unused_after_30m_and_evicts_lru_at_cap", func(t *testing.T) {
		t.Parallel()

		repo := oauth.New(dbtest.OpenDB(t))
		base := int64(1_700_000_000)

		// Active client with a live token must never be evicted by DCR churn.
		active := entity.OAuthClient{
			ClientID:                "cid-active",
			ClientName:              "Active",
			RedirectURIs:            []string{"https://example.com/cb"},
			TokenEndpointAuthMethod: "none",
			CreatedAt:               base,
			LastUsedAt:              base,
		}
		require.NoError(t, repo.CreateClient(t.Context(), active, base))
		require.NoError(t, repo.CreateToken(t.Context(), entity.OAuthRefreshToken{
			TokenHash:       "tok-active",
			FamilyID:        "fam-active",
			ClientID:        "cid-active",
			CredEpoch:       "ep1",
			Resource:        "https://sub.example/mcp",
			Scope:           "mcp:read",
			ExpiresAt:       base + 86400,
			FamilyExpiresAt: base + 86400*90,
			CreatedAt:       base,
		}, base))

		// Fill remaining 199 slots with unused clients.
		for i := range 199 {
			c := entity.OAuthClient{
				ClientID:                fmt.Sprintf("cid-%03d", i),
				RedirectURIs:            []string{"https://example.com/cb"},
				TokenEndpointAuthMethod: "none",
				CreatedAt:               base + int64(i),
			}
			require.NoError(t, repo.CreateClient(t.Context(), c, base+int64(i)))
		}

		// 201st client at base+200 evicts cid-000 (oldest unused), preserves cid-active.
		extra := entity.OAuthClient{
			ClientID:                "cid-extra",
			RedirectURIs:            []string{"https://example.com/cb"},
			TokenEndpointAuthMethod: "none",
			CreatedAt:               base + 200,
		}
		require.NoError(t, repo.CreateClient(t.Context(), extra, base+200))

		_, err := repo.GetClient(t.Context(), "cid-000")
		assert.ErrorIs(t, err, entity.ErrOAuthInvalidClient)

		gotActive, err := repo.GetClient(t.Context(), "cid-active")
		require.NoError(t, err)
		assert.Equal(t, "cid-active", gotActive.ClientID)
	})
}

func TestRepository_ConsumeCode_ReplayRevokesFamily(t *testing.T) {
	t.Parallel()

	repo := oauth.New(dbtest.OpenDB(t))
	now := int64(1_700_000_000)

	require.NoError(t, repo.UpsertClient(t.Context(), entity.OAuthClient{
		ClientID:                "cid-1",
		ClientName:              "Test",
		RedirectURIs:            []string{"https://example.com/cb"},
		TokenEndpointAuthMethod: "none",
		CreatedAt:               now,
		LastUsedAt:              now,
	}))

	code := entity.OAuthCode{
		CodeHash:      "code-hash-1",
		ClientID:      "cid-1",
		RedirectURI:   "https://example.com/cb",
		CodeChallenge: "challenge",
		Resource:      "https://sub.example/mcp",
		Scope:         "mcp:read mcp:write",
		ExpiresAt:     now + 60,
	}
	require.NoError(t, repo.CreateCode(t.Context(), code))

	consumed, err := repo.ConsumeCode(t.Context(), "code-hash-1", "fam-1", now+5)
	require.NoError(t, err)
	assert.Equal(t, "fam-1", consumed.FamilyID)

	require.NoError(t, repo.CreateToken(t.Context(), entity.OAuthRefreshToken{
		TokenHash:       "rt-1",
		FamilyID:        "fam-1",
		ClientID:        "cid-1",
		CredEpoch:       "ep1",
		Resource:        "https://sub.example/mcp",
		Scope:           "mcp:read mcp:write",
		ExpiresAt:       now + 3600,
		FamilyExpiresAt: now + 86400,
		CreatedAt:       now + 5,
	}, now+5))

	active, err := repo.FamilyActive(t.Context(), "fam-1", "ep1", now+10)
	require.NoError(t, err)
	assert.True(t, active)

	// Replaying the already-used code must fail with ErrOAuthCodeReplay AND revoke fam-1.
	_, err = repo.ConsumeCode(t.Context(), "code-hash-1", "fam-2", now+15)
	assert.ErrorIs(t, err, entity.ErrOAuthCodeReplay)

	active, err = repo.FamilyActive(t.Context(), "fam-1", "ep1", now+16)
	require.NoError(t, err)
	assert.False(t, active)
}

func TestRepository_RotateToken_And_Sessions(t *testing.T) {
	t.Parallel()

	repo := oauth.New(dbtest.OpenDB(t))
	now := int64(1_700_000_000)

	require.NoError(t, repo.UpsertClient(t.Context(), entity.OAuthClient{
		ClientID:                "cid-1",
		ClientName:              "Gemini",
		RedirectURIs:            []string{"https://example.com/cb"},
		TokenEndpointAuthMethod: "client_secret_basic",
		CreatedAt:               now,
		LastUsedAt:              now,
	}))

	require.NoError(t, repo.CreateToken(t.Context(), entity.OAuthRefreshToken{
		TokenHash:       "rt-1",
		FamilyID:        "fam-1",
		ClientID:        "cid-1",
		CredEpoch:       "ep1",
		Resource:        "https://sub.example/mcp",
		Scope:           "mcp:read mcp:write",
		ExpiresAt:       now + 3600,
		FamilyExpiresAt: now + 7200,
		CreatedAt:       now,
	}, now))

	// Scope escalation is rejected without burning the token.
	_, err := repo.RotateToken(t.Context(), "cid-1", "rt-1", "rt-bad", "ep1", "mcp:admin", now+7000, now+10)
	assert.ErrorIs(t, err, entity.ErrOAuthInvalidScope)

	// Valid rotation narrows scope and clamps expires_at to family_expires_at.
	rot, err := repo.RotateToken(t.Context(), "cid-1", "rt-1", "rt-2", "ep1", "mcp:read", now+10000, now+20)
	require.NoError(t, err)
	assert.Equal(t, "fam-1", rot.FamilyID)
	assert.Equal(t, "mcp:read", rot.Scope)
	assert.Equal(t, now+7200, rot.ExpiresAt)

	sessions, err := repo.ListActiveSessions(t.Context(), "ep1", now+25)
	require.NoError(t, err)
	require.Len(t, sessions, 1)
	assert.Equal(t, "fam-1", sessions[0].FamilyID)
	assert.Equal(t, "Gemini", sessions[0].ClientName)
	assert.Equal(t, "mcp:read", sessions[0].Scope)
	assert.Equal(t, now, sessions[0].CreatedAt)

	// Different cred_epoch sees no active sessions and FamilyActive=false.
	active, err := repo.FamilyActive(t.Context(), "fam-1", "ep2", now+25)
	require.NoError(t, err)
	assert.False(t, active)

	// Reusing old rt-1 revokes the entire family (including rt-2).
	_, err = repo.RotateToken(t.Context(), "cid-1", "rt-1", "rt-3", "ep1", "", now+7200, now+30)
	assert.ErrorIs(t, err, entity.ErrOAuthTokenReuse)

	active, err = repo.FamilyActive(t.Context(), "fam-1", "ep1", now+31)
	require.NoError(t, err)
	assert.False(t, active)

	// Subsequent rotation of rt-2 also detects revocation.
	_, err = repo.RotateToken(t.Context(), "cid-1", "rt-2", "rt-4", "ep1", "", now+7200, now+32)
	assert.ErrorIs(t, err, entity.ErrOAuthTokenReuse)
}

func TestRepository_Revocation_And_GC(t *testing.T) {
	t.Parallel()

	repo := oauth.New(dbtest.OpenDB(t))
	now := int64(1_700_000_000)

	require.NoError(t, repo.UpsertClient(t.Context(), entity.OAuthClient{
		ClientID:                "cid-1",
		ClientName:              "Codex",
		RedirectURIs:            []string{"http://localhost:9000/cb"},
		TokenEndpointAuthMethod: "none",
		CreatedAt:               now,
		LastUsedAt:              now,
	}))

	for _, f := range []struct{ tok, fam string }{
		{"rt-a", "fam-a"},
		{"rt-b", "fam-b"},
		{"rt-c", "fam-c"},
	} {
		require.NoError(t, repo.CreateToken(t.Context(), entity.OAuthRefreshToken{
			TokenHash:       f.tok,
			FamilyID:        f.fam,
			ClientID:        "cid-1",
			CredEpoch:       "ep1",
			Resource:        "https://sub.example/mcp",
			Scope:           "mcp:read",
			ExpiresAt:       now + 3600,
			FamilyExpiresAt: now + 86400,
			CreatedAt:       now,
		}, now))
	}

	require.NoError(t, repo.RevokeByTokenHash(t.Context(), "cid-1", "rt-a", now+10))

	active, err := repo.FamilyActive(t.Context(), "fam-a", "ep1", now+11)
	require.NoError(t, err)
	assert.False(t, active)

	require.NoError(t, repo.RevokeFamily(t.Context(), "fam-b", now+12))
	assert.ErrorIs(t, repo.RevokeFamily(t.Context(), "fam-b", now+13), entity.ErrOAuthSessionNotFound)

	count, err := repo.RevokeAll(t.Context(), now+14)
	require.NoError(t, err)
	assert.Equal(t, int64(1), count)

	// GC runs cleanly without errors.
	require.NoError(t, repo.GC(t.Context(), now+30*86400))
}
