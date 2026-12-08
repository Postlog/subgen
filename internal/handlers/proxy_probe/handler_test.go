package proxy_probe

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/oas"
)

func TestHandler_ProxyTest(t *testing.T) {
	t.Parallel()

	t.Run("success", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		svc := NewMockproxiesService(ctrl)
		svc.EXPECT().ComposeURLForProxy(gomock.Any(), int64(0), "socks5://172.18.0.1:10898", "", "", false).Return("socks5://172.18.0.1:10898", nil)
		svc.EXPECT().Test(gomock.Any(), "socks5://172.18.0.1:10898").Return(14*time.Millisecond, nil)

		res, err := New(svc).ProxyTest(context.Background(), &oas.ProxyTestReq{URL: "socks5://172.18.0.1:10898"})
		require.NoError(t, err)
		require.Equal(t, &oas.MessageResponse{Message: "Proxy reachable (14 ms)"}, res)
	})

	t.Run("invalid_url", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		svc := NewMockproxiesService(ctrl)
		svc.EXPECT().ComposeURLForProxy(gomock.Any(), int64(0), "bad", "", "", false).Return("bad", nil)
		svc.EXPECT().Test(gomock.Any(), "bad").Return(time.Duration(0), entity.ErrValidationProxyURL)

		res, err := New(svc).ProxyTest(context.Background(), &oas.ProxyTestReq{URL: "bad"})
		require.NoError(t, err)
		require.Equal(t, &oas.ProxyTestBadRequest{ErrMessage: MsgInvalidURL}, res)
	})

	t.Run("password_required_on_endpoint_change", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		svc := NewMockproxiesService(ctrl)
		svc.EXPECT().ComposeURLForProxy(gomock.Any(), int64(5), "socks5://other:1080", "", "", true).Return("", entity.ErrValidationProxyPasswordRequired)

		res, err := New(svc).ProxyTest(context.Background(), &oas.ProxyTestReq{ID: oas.NewOptInt64(5), URL: "socks5://other:1080"})
		require.NoError(t, err)
		require.Equal(t, &oas.ProxyTestBadRequest{ErrMessage: MsgPasswordRequired}, res)
	})

	t.Run("unreachable", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		svc := NewMockproxiesService(ctrl)
		svc.EXPECT().ComposeURLForProxy(gomock.Any(), int64(0), "socks5://127.0.0.1:19999", "", "", false).Return("socks5://127.0.0.1:19999", nil)
		svc.EXPECT().Test(gomock.Any(), "socks5://127.0.0.1:19999").Return(time.Duration(0), errors.New("SOCKS5 greeting read: EOF"))

		res, err := New(svc).ProxyTest(context.Background(), &oas.ProxyTestReq{URL: "socks5://127.0.0.1:19999"})
		require.NoError(t, err)
		require.Equal(t, &oas.ProxyTestBadRequest{ErrMessage: MsgUnreachable + "SOCKS5 greeting read: EOF"}, res)
	})
}
