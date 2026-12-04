package fleet

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/postlog/subgen/internal/entity"
)

func TestService_PanelFleet(t *testing.T) {
	t.Parallel()
	t.Run("parallel.nodes", testParallelPanels)
	t.Run("invalidated.late_reply", testLateReply)
	t.Run("shared.cancelled_waiter", testSharedObservation)
	t.Run("expiry.complete_and_partial", testObservationExpiry)
}

func testParallelPanels(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	nodes := NewMocknodesRepo(ctrl)
	client := NewMockpanelService(ctrl)

	nodes.EXPECT().List(gomock.Any()).Return([]entity.Node{{Name: "RU"}, {Name: "NL"}}, nil)

	// Neither request may finish until the other starts.
	started := make(chan struct{}, 2)
	release := make(chan struct{})

	client.EXPECT().ListInbounds(gomock.Any(), entity.PanelTarget{}).Times(2).DoAndReturn(
		func(ctx context.Context, _ entity.PanelTarget) ([]entity.PanelInbound, error) {
			deadline, ok := ctx.Deadline()
			assert.True(t, ok)
			assert.InDelta(t, 3, time.Until(deadline).Seconds(), 0.5)

			started <- struct{}{}

			select {
			case <-release:
			case <-ctx.Done():
				t.Error("panel requests did not overlap")
			}

			return nil, context.DeadlineExceeded
		})

	go func() {
		<-started
		<-started
		close(release)
	}()

	f, err := New(client, nodes, nil).PanelFleet(t.Context(), false)
	require.NoError(t, err)
	assert.Equal(t, []string{"RU", "NL"}, f.UnreachableNodes)
}

func testLateReply(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	nodes := NewMocknodesRepo(ctrl)
	panel := NewMockpanelService(ctrl)
	s := New(panel, nodes, nil)
	in := entity.Inbound{ID: 1, Kind: entity.InboundKindVLESS, Port: 443}
	nodes.EXPECT().List(gomock.Any()).Return([]entity.Node{{Inbounds: []entity.Inbound{in}}}, nil).Times(3)

	sample := func(up int64) []entity.PanelInbound {
		return []entity.PanelInbound{{Port: 443, Enable: true, Stats: []entity.PanelClientStat{{Enable: true, SubID: "sub", Up: up}}}}
	}
	started := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error, 1)

	panel.EXPECT().ListInbounds(gomock.Any(), entity.PanelTarget{}).DoAndReturn(func(ctx context.Context, _ entity.PanelTarget) ([]entity.PanelInbound, error) {
		close(started)

		select {
		case <-release:
			return sample(100), nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	})
	panel.EXPECT().ListInbounds(gomock.Any(), entity.PanelTarget{}).Return(sample(200), nil)
	panel.EXPECT().ListInbounds(gomock.Any(), entity.PanelTarget{}).Return(sample(0), nil)

	go func() {
		_, err := s.PanelFleet(t.Context(), true)
		done <- err
	}()

	<-started
	s.InvalidateObservations()
	fresh, err := s.PanelFleet(t.Context(), true)
	require.NoError(t, err)
	require.EqualValues(t, 200, fresh.Sub("sub").Up)
	close(release)
	require.NoError(t, <-done)
	nodes.EXPECT().SubscriptionInbounds(gomock.Any(), int64(1)).Return(nil, nil)

	sub, hasUsage, err := s.Subscriber(t.Context(), entity.User{ID: 1, SubID: "sub"})
	require.NoError(t, err)
	require.True(t, hasUsage)
	require.EqualValues(t, 200, sub.Up)
	cached, err := s.PanelFleet(t.Context(), true)
	require.NoError(t, err)
	require.Same(t, fresh, cached)
	// An actual counter reset on a later poll is authoritative.
	reset, err := s.PanelFleet(t.Context(), false)
	require.NoError(t, err)
	require.Zero(t, reset.Sub("sub").Up)
}

func testSharedObservation(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ctrl := gomock.NewController(t)
		nodes := NewMocknodesRepo(ctrl)
		panel := NewMockpanelService(ctrl)
		s := New(panel, nodes, nil)
		started := make(chan struct{})
		release := make(chan struct{})

		nodes.EXPECT().List(gomock.Any()).Return([]entity.Node{{Name: "one"}}, nil)
		panel.EXPECT().ListInbounds(gomock.Any(), entity.PanelTarget{}).DoAndReturn(func(ctx context.Context, _ entity.PanelTarget) ([]entity.PanelInbound, error) {
			close(started)

			select {
			case <-release:
				return nil, nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		})

		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		done := make(chan error, 1)

		go func() {
			_, err := s.PanelFleet(ctx, true)
			done <- err
		}()

		<-started

		second := make(chan error, 1)

		go func() {
			_, err := s.PanelFleet(t.Context(), false)
			second <- err
		}()

		synctest.Wait()
		cancel()
		require.ErrorIs(t, <-done, context.Canceled)
		close(release)
		require.NoError(t, <-second)

		_, err := s.PanelFleet(t.Context(), true)
		require.NoError(t, err)
	})
}

func testObservationExpiry(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ctrl := gomock.NewController(t)
		nodes := NewMocknodesRepo(ctrl)
		panel := NewMockpanelService(ctrl)
		s := New(panel, nodes, nil)
		nodes.EXPECT().List(gomock.Any()).Return([]entity.Node{{Name: "one"}}, nil).Times(3)
		panel.EXPECT().ListInbounds(gomock.Any(), entity.PanelTarget{}).Return(nil, nil)
		panel.EXPECT().ListInbounds(gomock.Any(), entity.PanelTarget{}).Return(nil, context.DeadlineExceeded)
		panel.EXPECT().ListInbounds(gomock.Any(), entity.PanelTarget{}).Return(nil, nil)

		for _, tc := range []struct {
			after       time.Duration
			unreachable int
		}{
			{0, 0}, {14 * time.Second, 0}, {time.Second, 1}, {2 * time.Second, 1}, {time.Second, 0},
		} {
			time.Sleep(tc.after)

			f, err := s.PanelFleet(t.Context(), true)
			require.NoError(t, err)
			require.Len(t, f.UnreachableNodes, tc.unreachable)
		}
	})
}
