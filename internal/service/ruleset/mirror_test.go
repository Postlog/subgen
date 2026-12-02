package ruleset

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/postlog/subgen/internal/mihomo"
)

func TestMirror_Get(t *testing.T) {
	t.Parallel()

	dbErr := errors.New("db read")

	type testCase struct {
		name             string
		buildRoutingMock func(*MockroutingRepo, string)
		configID         int64
		status           int
		body             string
		want             string
		err              error
		wantErr          bool
		hits             int32
	}

	providers := func(r *MockroutingRepo, url string) {
		r.EXPECT().MirroredProviders(gomock.Any()).Return([]mihomo.RuleProvider{{ConfigID: 1, Name: "test", Format: "yaml", URL: url}}, nil).Times(2)
	}

	tt := []testCase{
		{name: "unknown", buildRoutingMock: func(r *MockroutingRepo, _ string) {
			r.EXPECT().MirroredProviders(gomock.Any()).Return(nil, nil).Times(2)
		}},
		{name: "catalog_error", err: dbErr, buildRoutingMock: func(r *MockroutingRepo, _ string) {
			r.EXPECT().MirroredProviders(gomock.Any()).Return(nil, dbErr).Times(2)
		}},
		{name: "cached", buildRoutingMock: providers, configID: 1, status: 200, body: "rules", want: "rules", hits: 1},
		{name: "legacy_url", buildRoutingMock: providers, status: 200, body: "rules", want: "rules", hits: 1},
		{name: "wrong_scope", buildRoutingMock: providers, configID: 2},
		{name: "empty_upstream", buildRoutingMock: providers, configID: 1, status: 200, wantErr: true, hits: 1},
		{name: "upstream_error", buildRoutingMock: providers, configID: 1, status: 502, wantErr: true, hits: 1},
	}
	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var hits atomic.Int32

			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				hits.Add(1)
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer upstream.Close()

			ctrl := gomock.NewController(t)
			repo := NewMockroutingRepo(ctrl)
			tc.buildRoutingMock(repo, upstream.URL)

			mirror := New(repo)
			for range 2 {
				data, err := mirror.Get(t.Context(), "test.yaml", tc.configID)
				if tc.wantErr {
					require.Error(t, err)
				} else {
					require.ErrorIs(t, err, tc.err)
				}

				assert.Equal(t, tc.want, string(data))
			}

			assert.Equal(t, tc.hits, hits.Load())
		})
	}
}

func TestMirrorRefreshAfterTTL(t *testing.T) {
	t.Parallel()

	var hits atomic.Int32

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		switch hits.Add(1) {
		case 1:
			_, _ = w.Write([]byte("first"))
		case 2:
			w.WriteHeader(http.StatusBadGateway)
		default:
			_, _ = w.Write([]byte("second"))
		}
	}))
	defer upstream.Close()

	repo := NewMockroutingRepo(gomock.NewController(t))
	repo.EXPECT().MirroredProviders(gomock.Any()).Return([]mihomo.RuleProvider{{ConfigID: 1, Name: "test", Format: "yaml", URL: upstream.URL, MirrorInterval: 1}}, nil).AnyTimes()
	mirror := New(repo)

	for i, want := range []string{"first", "first", "second"} {
		if i > 0 {
			time.Sleep(time.Second)
		}

		data, err := mirror.Get(context.Background(), "test.yaml", 1)
		require.NoError(t, err)
		assert.Equal(t, want, string(data))
	}

	assert.EqualValues(t, 3, hits.Load())
}

func TestMirror_GetScopedSources(t *testing.T) {
	t.Parallel()

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(r.URL.Path))
	}))
	defer upstream.Close()

	repo := NewMockroutingRepo(gomock.NewController(t))
	repo.EXPECT().MirroredProviders(gomock.Any()).Return([]mihomo.RuleProvider{
		{ConfigID: 8, Name: "local", Format: "yaml", URL: upstream.URL + "/base"},
		{ConfigID: 5, Name: "local", Format: "yaml", URL: upstream.URL + "/personal"},
	}, nil).Times(3)

	mirror := New(repo)
	for _, tc := range []struct {
		configID int64
		want     string
	}{{5, "/personal"}, {8, "/base"}, {0, "/base"}} {
		got, err := mirror.Get(t.Context(), "local.yaml", tc.configID)
		require.NoError(t, err)
		assert.Equal(t, tc.want, string(got))
	}
}
