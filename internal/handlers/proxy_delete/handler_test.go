package proxy_delete

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/oas"
)

func TestHandler_ProxyDelete(t *testing.T) {
	t.Parallel()

	t.Run("success", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		svc := NewMockproxiesService(ctrl)
		svc.EXPECT().Delete(gomock.Any(), int64(3)).Return(nil)

		res, err := New(svc).ProxyDelete(context.Background(), &oas.ProxyDeleteReq{ID: 3})
		require.NoError(t, err)
		require.Equal(t, &oas.MessageResponse{Message: MsgDeleted}, res)
	})

	t.Run("not_found", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		svc := NewMockproxiesService(ctrl)
		svc.EXPECT().Delete(gomock.Any(), int64(99)).Return(entity.ErrProxyNotFound)

		res, err := New(svc).ProxyDelete(context.Background(), &oas.ProxyDeleteReq{ID: 99})
		require.NoError(t, err)
		require.Equal(t, &oas.ProxyDeleteNotFound{ErrMessage: MsgNotFound}, res)
	})
}
