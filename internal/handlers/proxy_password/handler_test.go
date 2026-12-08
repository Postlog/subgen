package proxy_password

import (
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/oas"
)

func TestHandler_ProxyPassword(t *testing.T) {
	t.Parallel()

	t.Run("ok", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		svc := NewMockproxiesService(ctrl)
		svc.EXPECT().Get(gomock.Any(), int64(3)).Return(entity.OutboundProxy{
			ID:  3,
			URL: "socks5://alice:s3cr%40t@127.0.0.1:1080",
		}, nil)

		res, err := New(svc).ProxyPassword(t.Context(), &oas.ProxyPasswordReq{ID: 3})
		require.NoError(t, err)

		ok, cast := res.(*oas.ProxyPasswordOK)
		require.True(t, cast)
		require.Equal(t, "s3cr@t", ok.Password)
	})

	t.Run("not_found", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		svc := NewMockproxiesService(ctrl)
		svc.EXPECT().Get(gomock.Any(), int64(99)).Return(entity.OutboundProxy{}, entity.ErrProxyNotFound)

		res, err := New(svc).ProxyPassword(t.Context(), &oas.ProxyPasswordReq{ID: 99})
		require.NoError(t, err)

		_, cast := res.(*oas.ProxyPasswordNotFound)
		require.True(t, cast)
	})
}
