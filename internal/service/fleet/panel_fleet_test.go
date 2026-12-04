package fleet

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/postlog/subgen/internal/entity"
)

func TestService_PanelFleet(t *testing.T) {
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

	f, err := New(client, nodes, nil).PanelFleet(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []string{"RU", "NL"}, f.UnreachableNodes)
}
