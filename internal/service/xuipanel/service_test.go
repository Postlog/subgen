package xuipanel

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/postlog/subgen/internal/entity"
)

func TestService_ListInbounds(t *testing.T) {
	t.Parallel()

	target := entity.PanelTarget{BaseURL: "one"}
	rows := []entity.PanelInbound{{ID: 7}}

	for _, tc := range []struct {
		name, version string
		err           error
	}{
		{"minimum", "3.1.0", nil},
		{"boundary.bulk", "v3.2.0", nil},
		{"current", "3.12.0", nil},
		{"error.before_minimum", "v3.0.2", entity.ErrUnsupportedPanelVersion},
		{"error.unknown", "dev", entity.ErrUnsupportedPanelVersion},
		{"error.incomplete", "3.2", entity.ErrUnsupportedPanelVersion},
		{"error.empty", "", entity.ErrUnsupportedPanelVersion},
		{"error.next_minor", "3.13.0", entity.ErrUnsupportedPanelVersion},
		{"error.prerelease", "v3.12.0-rc.1", entity.ErrUnsupportedPanelVersion},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			m := NewMockpanelClient(gomock.NewController(t))
			m.EXPECT().PanelVersion(gomock.Any(), target).Return(tc.version, nil)

			if tc.err == nil {
				m.EXPECT().ListInbounds(gomock.Any(), target).Return(rows, nil)
			}

			got, err := New(m).ListInbounds(t.Context(), target)
			require.ErrorIs(t, err, tc.err)

			if tc.err == nil {
				require.Equal(t, rows, got)
			}
		})
	}

	t.Run("concurrent.discovery_refresh_and_recovery", func(t *testing.T) {
		t.Parallel()

		other := entity.PanelTarget{BaseURL: "two"}
		m := NewMockpanelClient(gomock.NewController(t))
		svc := New(m)
		now := time.Now()
		svc.now = func() time.Time { return now }

		gomock.InOrder(
			m.EXPECT().PanelVersion(gomock.Any(), target).Return("", context.DeadlineExceeded),
			m.EXPECT().PanelVersion(gomock.Any(), target).Return("3.1.0", nil),
		)
		_, err := svc.ListInbounds(t.Context(), target)
		require.ErrorIs(t, err, context.DeadlineExceeded)

		const count = 16
		m.EXPECT().ListInbounds(gomock.Any(), target).Return(rows, nil).Times(count)

		var wg sync.WaitGroup
		for range count {
			wg.Go(func() {
				_, e := svc.ListInbounds(t.Context(), target)
				if e != nil {
					t.Errorf("list: %v", e)
				}
			})
		}

		wg.Wait()
		m.EXPECT().PanelVersion(gomock.Any(), other).Return("3.0.2", nil)
		_, err = svc.ListInbounds(t.Context(), other)
		require.ErrorIs(t, err, entity.ErrUnsupportedPanelVersion)

		now = now.Add(versionTTL)

		m.EXPECT().PanelVersion(gomock.Any(), target).Return("3.12.0", nil)
		m.EXPECT().AttachClients(gomock.Any(), target, []string{"a"}, 8).Return([]string{"a"}, nil)
		got, err := svc.AttachClients(t.Context(), target, []string{"a"}, 8)
		require.NoError(t, err)
		require.Equal(t, []string{"a"}, got)
	})
}

func TestService_CreateClients(t *testing.T) {
	t.Parallel()

	target := entity.PanelTarget{BaseURL: "one"}
	emails := []string{"a", "b"}
	clients := []entity.ClientSpec{{Email: "a"}, {Email: "b"}}

	failed := errors.New("panel unavailable")
	for _, tc := range []struct {
		name, version        string
		buildPanelClientMock func(*MockpanelClient)
		want                 []string
		err                  error
	}{
		{"success.bulk", "v3.2.0", func(m *MockpanelClient) {
			m.EXPECT().CreateClients(gomock.Any(), target, clients, 8).Return(emails, nil)
		}, emails, nil},
		{"success.individual", "v3.1.0", func(m *MockpanelClient) {
			gomock.InOrder(m.EXPECT().AddClient(gomock.Any(), target, []int{8}, clients[0]).Return(nil), m.EXPECT().AddClient(gomock.Any(), target, []int{8}, clients[1]).Return(nil))
		}, emails, nil},
		{"error.partial", "v3.1.0", func(m *MockpanelClient) {
			gomock.InOrder(m.EXPECT().AddClient(gomock.Any(), target, []int{8}, clients[0]).Return(nil), m.EXPECT().AddClient(gomock.Any(), target, []int{8}, clients[1]).Return(failed))
		}, emails[:1], failed},
		{"error.unknown_outcome", "3.12.0", func(m *MockpanelClient) {
			m.EXPECT().CreateClients(gomock.Any(), target, clients, 8).Return(nil, context.DeadlineExceeded)
		}, nil, context.DeadlineExceeded},
		{"error.unsupported", "2.9.4", nil, nil, entity.ErrUnsupportedPanelVersion},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			m := NewMockpanelClient(gomock.NewController(t))
			m.EXPECT().PanelVersion(gomock.Any(), target).Return(tc.version, nil)

			if tc.buildPanelClientMock != nil {
				tc.buildPanelClientMock(m)
			}

			got, err := New(m).CreateClients(t.Context(), target, clients, 8)
			require.ErrorIs(t, err, tc.err)
			require.Equal(t, tc.want, got)
		})
	}
}

func TestService_AttachClients(t *testing.T) {
	t.Parallel()

	target := entity.PanelTarget{BaseURL: "one"}
	emails := []string{"a", "b"}

	failed := errors.New("panel unavailable")
	for _, tc := range []struct {
		name, version        string
		buildPanelClientMock func(*MockpanelClient)
		want                 []string
		err                  error
	}{
		{"success.bulk", "v3.2.0", func(m *MockpanelClient) {
			m.EXPECT().AttachClients(gomock.Any(), target, emails, 8).Return(emails, nil)
		}, emails, nil},
		{"success.individual", "v3.1.0", func(m *MockpanelClient) {
			gomock.InOrder(m.EXPECT().AttachClient(gomock.Any(), target, "a", 8).Return(nil), m.EXPECT().AttachClient(gomock.Any(), target, "b", 8).Return(nil))
		}, emails, nil},
		{"error.partial", "v3.1.0", func(m *MockpanelClient) {
			gomock.InOrder(m.EXPECT().AttachClient(gomock.Any(), target, "a", 8).Return(nil), m.EXPECT().AttachClient(gomock.Any(), target, "b", 8).Return(failed))
		}, emails[:1], failed},
		{"error.unknown_outcome", "3.12.0", func(m *MockpanelClient) {
			m.EXPECT().AttachClients(gomock.Any(), target, emails, 8).Return(nil, context.DeadlineExceeded)
		}, nil, context.DeadlineExceeded},
		{"error.unsupported", "2.9.4", nil, nil, entity.ErrUnsupportedPanelVersion},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			m := NewMockpanelClient(gomock.NewController(t))
			m.EXPECT().PanelVersion(gomock.Any(), target).Return(tc.version, nil)

			if tc.buildPanelClientMock != nil {
				tc.buildPanelClientMock(m)
			}

			got, err := New(m).AttachClients(t.Context(), target, emails, 8)
			require.ErrorIs(t, err, tc.err)
			require.Equal(t, tc.want, got)
		})
	}
}

func TestService_InboundOptions(t *testing.T) {
	t.Parallel()
	m := NewMockpanelClient(gomock.NewController(t))
	target := entity.PanelTarget{BaseURL: "one"}
	rows := []entity.PanelInbound{{ID: 7, Port: 443}}

	m.EXPECT().PanelVersion(gomock.Any(), target).Return("3.1.0", nil)
	m.EXPECT().InboundOptions(gomock.Any(), target).Return(rows, nil)
	got, err := New(m).InboundOptions(t.Context(), target)
	require.NoError(t, err)
	require.Equal(t, rows, got)
}

func TestService_ClientBinding(t *testing.T) {
	t.Parallel()
	m := NewMockpanelClient(gomock.NewController(t))
	target := entity.PanelTarget{BaseURL: "one"}
	record := entity.PanelClient{Email: "alice", Flow: "xtls-rprx-vision"}

	m.EXPECT().PanelVersion(gomock.Any(), target).Return("v3.2.7", nil)
	m.EXPECT().ClientBinding(gomock.Any(), target, "alice").Return(record, []int{2, 7}, nil)
	got, ids, err := New(m).ClientBinding(t.Context(), target, "alice")
	require.NoError(t, err)
	require.Equal(t, record, got)
	require.Equal(t, []int{2, 7}, ids)
}

func TestService_AddClient(t *testing.T) {
	t.Parallel()
	m := NewMockpanelClient(gomock.NewController(t))
	target := entity.PanelTarget{BaseURL: "one"}
	record := entity.ClientSpec{Email: "alice", SubID: "sub-a"}

	m.EXPECT().PanelVersion(gomock.Any(), target).Return("3.1.0", nil)
	m.EXPECT().AddClient(gomock.Any(), target, []int{1, 2}, record).Return(context.DeadlineExceeded)
	require.ErrorIs(t, New(m).AddClient(t.Context(), target, []int{1, 2}, record), context.DeadlineExceeded)
}

func TestService_DelClient(t *testing.T) {
	t.Parallel()

	target := entity.PanelTarget{BaseURL: "one"}
	m := NewMockpanelClient(gomock.NewController(t))
	m.EXPECT().PanelVersion(gomock.Any(), target).Return("3.12.0", nil)
	m.EXPECT().DelClient(gomock.Any(), target, "alice").Return(nil)
	require.NoError(t, New(m).DelClient(t.Context(), target, "alice"))
}

func TestService_CheckCompatibility(t *testing.T) {
	t.Parallel()
	m := NewMockpanelClient(gomock.NewController(t))
	target := entity.PanelTarget{BaseURL: "one"}
	svc := New(m)
	gomock.InOrder(
		m.EXPECT().PanelVersion(gomock.Any(), target).Return("3.1.0", nil),
		m.EXPECT().PanelVersion(gomock.Any(), target).Return("3.0.2", nil),
	)
	require.NoError(t, svc.CheckCompatibility(t.Context(), target))
	err := svc.CheckCompatibility(t.Context(), target)

	var detail *entity.PanelVersionError
	require.ErrorAs(t, err, &detail)
	require.Equal(t, &entity.PanelVersionError{Reported: "3.0.2", Minimum: "v3.1.0", Before: "v3.13.0"}, detail)
	require.ErrorIs(t, svc.DelClient(t.Context(), target, "alice"), entity.ErrUnsupportedPanelVersion)
}
