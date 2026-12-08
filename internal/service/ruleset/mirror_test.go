package ruleset

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/mihomo"
)

func newTestMirror(repo routingRepo, dir string) *Mirror {
	return NewWithClient(repo, nil, dir, NewUnsafeHTTPClient(downloadTimeout))
}

func TestMirror_Get(t *testing.T) {
	t.Parallel()

	dbErr := errors.New("db read")

	type testCase struct {
		name             string
		buildRoutingMock func(*MockroutingRepo, string)
		writeBody        func(http.ResponseWriter)
		wantSize         int64
		file             string
		configID         int64
		status           int
		body             string
		want             string
		err              error
		wantErr          bool
		hits             int32
	}

	providers := func(r *MockroutingRepo, url string) {
		r.EXPECT().MirroredProviders(gomock.Any()).Return([]mihomo.RuleProvider{{ConfigID: 1, Name: "test", Format: "text", URL: url}}, nil)
	}

	tt := []testCase{
		{
			name: "success.large_mrs", status: 200, file: "large.mrs", hits: 1, wantSize: 4 + (65 << 20),
			buildRoutingMock: func(r *MockroutingRepo, url string) {
				r.EXPECT().MirroredProviders(gomock.Any()).Return([]mihomo.RuleProvider{{ConfigID: 1, Name: "large", Format: "mrs", URL: url}}, nil)
			},
			writeBody: func(w http.ResponseWriter) {
				_, _ = w.Write([]byte{0x28, 0xB5, 0x2F, 0xFD})

				chunk := make([]byte, 64<<10)
				for range 65 * 16 {
					_, _ = w.Write(chunk)
				}
			},
		},
		{
			name: "error.truncated_body", buildRoutingMock: providers, status: 200, configID: 1, hits: 1, wantErr: true,
			writeBody: func(w http.ResponseWriter) {
				w.Header().Set("Content-Length", "1000")
				_, _ = io.WriteString(w, "apparently valid text")
			},
		},
		{name: "unknown", buildRoutingMock: func(r *MockroutingRepo, _ string) {
			r.EXPECT().MirroredProviders(gomock.Any()).Return(nil, nil)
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

				if tc.writeBody != nil {
					tc.writeBody(w)
					return
				}

				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer upstream.Close()

			ctrl := gomock.NewController(t)
			repo := NewMockroutingRepo(ctrl)
			repo.EXPECT().MirrorRevision(gomock.Any()).Return(int64(1), nil).Times(2)
			tc.buildRoutingMock(repo, upstream.URL)

			dir := t.TempDir()
			mirror := newTestMirror(repo, dir)

			file := tc.file
			if file == "" {
				file = "test.txt"
			}

			for range 2 {
				data, err := mirror.Get(t.Context(), file, tc.configID)
				if tc.wantErr {
					require.ErrorIs(t, err, entity.ErrMirrorUnavailable)
				} else {
					require.ErrorIs(t, err, tc.err)
				}

				switch {
				case tc.wantSize > 0:
					require.NotNil(t, data)
					n, err := io.Copy(io.Discard, data)
					require.NoError(t, data.Close())
					require.NoError(t, err)
					assert.Equal(t, tc.wantSize, n)
				case data != nil:
					assert.Equal(t, tc.want, readMirror(t, data))
				default:
					assert.Empty(t, tc.want)
				}
			}

			assert.Equal(t, tc.hits, hits.Load())

			if tc.wantErr {
				entries, err := os.ReadDir(dir)
				require.NoError(t, err)

				for _, entry := range entries {
					assert.Equal(t, ".lock", filepath.Ext(entry.Name()))
				}
			}
		})
	}
}

func TestMirror_GetScopedSources(t *testing.T) {
	t.Parallel()

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(r.URL.Path))
	}))
	defer upstream.Close()

	repo := NewMockroutingRepo(gomock.NewController(t))
	repo.EXPECT().MirrorRevision(gomock.Any()).Return(int64(1), nil).Times(3)
	repo.EXPECT().MirroredProviders(gomock.Any()).Return([]mihomo.RuleProvider{
		{ConfigID: 8, Name: "local", Format: "text", URL: upstream.URL + "/base"},
		{ConfigID: 5, Name: "local", Format: "text", URL: upstream.URL + "/personal"},
	}, nil)

	mirror := newTestMirror(repo, t.TempDir())
	for _, tc := range []struct {
		configID int64
		want     string
	}{{5, "/personal"}, {8, "/base"}, {0, "/base"}} {
		got, err := mirror.Get(t.Context(), "local.txt", tc.configID)
		require.NoError(t, err)
		assert.Equal(t, tc.want, readMirror(t, got))
	}
}

func readMirror(t *testing.T, data io.ReadCloser) string {
	t.Helper()

	require.NotNil(t, data)
	defer data.Close()

	b, err := io.ReadAll(data)
	require.NoError(t, err)

	return string(b)
}

func TestMirror_ScheduledPublication(t *testing.T) {
	t.Parallel()

	var hits atomic.Int32

	release := make(chan struct{})

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch hits.Add(1) {
		case 1:
			_, _ = io.WriteString(w, "old")
		case 2:
			_, _ = io.WriteString(w, "ne")
			_ = http.NewResponseController(w).Flush()

			select {
			case <-release:
			case <-r.Context().Done():
				return
			}

			_, _ = io.WriteString(w, "w")
		default:
			_, _ = io.WriteString(w, "<html>upstream unavailable</html>")
		}
	}))
	defer upstream.Close()

	unblock := sync.OnceFunc(func() { close(release) })
	defer unblock()

	p := mihomo.RuleProvider{ConfigID: 1, Name: "one", Format: "text", URL: upstream.URL}
	duplicate := p
	duplicate.Name = "two"
	duplicate.MirrorInterval = 10
	repo := NewMockroutingRepo(gomock.NewController(t))
	repo.EXPECT().MirrorRevision(gomock.Any()).Return(int64(1), nil).AnyTimes()
	repo.EXPECT().MirroredProviders(gomock.Any()).Return([]mihomo.RuleProvider{p, duplicate}, nil).AnyTimes()

	dir := t.TempDir()
	api, cron := newTestMirror(repo, dir), newTestMirror(repo, dir)
	require.NoError(t, cron.RefreshDue(t.Context()))
	require.NoError(t, cron.RefreshDue(t.Context()))
	assert.EqualValues(t, 1, hits.Load())

	expired := time.Now().Add(-time.Minute)
	require.NoError(t, os.Chtimes(cron.path(p), expired, expired))

	old, err := api.Get(t.Context(), "two.txt", 1)
	require.NoError(t, err)

	t.Cleanup(func() { _ = old.Close() })

	assert.EqualValues(t, 1, hits.Load())

	refreshed := make(chan error, 1)
	go func() { refreshed <- cron.RefreshDue(t.Context()) }()

	// The first chunk must reach disk while the upstream is still sending.
	require.Eventually(t, func() bool {
		info, err := os.Stat(cron.path(p) + ".part")
		return err == nil && info.Size() == 2
	}, 3*time.Second, 10*time.Millisecond)

	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()

	during, err := api.Get(ctx, "one.txt", 1)
	require.NoError(t, err)
	assert.Equal(t, "old", readMirror(t, during))

	unblock()

	require.NoError(t, <-refreshed)

	oldBytes, err := io.ReadAll(old)
	require.NoError(t, err)
	assert.Equal(t, "old", string(oldBytes))
	require.NoError(t, os.Chtimes(cron.path(p), expired, expired))
	require.ErrorIs(t, cron.RefreshDue(t.Context()), entity.ErrMirrorUnavailable)
	after, err := newTestMirror(repo, dir).Get(t.Context(), "one.txt", 1)
	require.NoError(t, err)
	assert.Equal(t, "new", readMirror(t, after))
	assert.EqualValues(t, 3, hits.Load())
}

func TestMirror_ColdConcurrentFetch(t *testing.T) {
	t.Parallel()

	var hits atomic.Int32

	started, release := make(chan struct{}), make(chan struct{})

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) == 1 {
			close(started)
		}

		select {
		case <-release:
		case <-r.Context().Done():
			return
		}

		_, _ = io.WriteString(w, "rules")
	}))
	defer upstream.Close()

	unblock := sync.OnceFunc(func() { close(release) })
	defer unblock()

	repo := NewMockroutingRepo(gomock.NewController(t))
	repo.EXPECT().MirrorRevision(gomock.Any()).Return(int64(1), nil).AnyTimes()
	repo.EXPECT().MirroredProviders(gomock.Any()).Return([]mihomo.RuleProvider{{ConfigID: 1, Name: "test", Format: "text", URL: upstream.URL}}, nil).AnyTimes()

	dir := t.TempDir()
	cron, api := newTestMirror(repo, dir), newTestMirror(repo, dir)

	refreshed := make(chan error, 1)
	go func() { refreshed <- cron.RefreshDue(t.Context()) }()

	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("download did not start")
	}

	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()

	_, err := api.Get(ctx, "test.txt", 1)
	require.ErrorIs(t, err, context.DeadlineExceeded)

	unblock()

	data, err := api.Get(t.Context(), "test.txt", 1)
	require.NoError(t, err)
	assert.Equal(t, "rules", readMirror(t, data))
	require.NoError(t, <-refreshed)
	assert.EqualValues(t, 1, hits.Load())
}

func TestMirror_RefreshContinuesAfterFailure(t *testing.T) {
	t.Parallel()

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/bad" {
			w.WriteHeader(http.StatusBadGateway)
			return
		}

		_, _ = io.WriteString(w, "good")
	}))
	defer upstream.Close()

	repo := NewMockroutingRepo(gomock.NewController(t))
	good := mihomo.RuleProvider{Name: "valid", URL: upstream.URL, Format: "text"}
	bad := mihomo.RuleProvider{Name: "broken", URL: upstream.URL + "/bad", Format: "text"}
	repo.EXPECT().MirroredProviders(gomock.Any()).Return([]mihomo.RuleProvider{bad, good}, nil)
	m := newTestMirror(repo, t.TempDir())
	require.ErrorIs(t, m.RefreshDue(t.Context()), entity.ErrMirrorUnavailable)
	b, err := os.ReadFile(m.path(good))
	require.NoError(t, err)
	assert.Equal(t, "good", string(b))
}

func TestMirror_GetAfterCatalogChange(t *testing.T) {
	t.Parallel()

	var hits atomic.Int32

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)

		_, _ = w.Write([]byte(r.URL.Path))
	}))
	defer upstream.Close()

	repo := NewMockroutingRepo(gomock.NewController(t))
	base := mihomo.RuleProvider{ConfigID: 1, Name: "test", Format: "text", URL: upstream.URL + "/first"}
	custom := base
	custom.ConfigID = 2
	moved := base
	moved.URL = upstream.URL + "/second"

	m := newTestMirror(repo, t.TempDir())
	for i, step := range []struct {
		providers            []mihomo.RuleProvider
		base, custom, legacy string
		hits                 int32
	}{
		{[]mihomo.RuleProvider{base, custom}, "/first", "/first", "/first", 1},
		{[]mihomo.RuleProvider{moved, custom}, "/second", "/first", "/second", 2},
		{[]mihomo.RuleProvider{custom}, "", "/first", "/first", 2},
		{nil, "", "", "", 2},
		{[]mihomo.RuleProvider{base}, "/first", "", "/first", 2},
	} {
		repo.EXPECT().MirrorRevision(gomock.Any()).Return(int64(i+1), nil).Times(3)
		repo.EXPECT().MirroredProviders(gomock.Any()).Return(step.providers, nil)

		for id, want := range []string{step.legacy, step.base, step.custom} {
			got, err := m.Get(t.Context(), "test.txt", int64(id))
			require.NoError(t, err)

			if want == "" {
				require.Nil(t, got)
				continue
			}

			require.Equal(t, want, readMirror(t, got))
		}

		require.Equal(t, step.hits, hits.Load())
	}
}
