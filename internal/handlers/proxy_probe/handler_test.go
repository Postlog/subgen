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
		svc := NewMockproxyTester(ctrl)
		svc.EXPECT().Test(gomock.Any(), "socks5://172.18.0.1:10898").Return(14*time.Millisecond, nil)

		res, err := New(svc).ProxyTest(context.Background(), &oas.ProxyTestReq{URL: "socks5://172.18.0.1:10898"})
		require.NoError(t, err)
		require.Equal(t, &oas.MessageResponse{Message: "Proxy reachable (14 ms)"}, res)
	})

	t.Run("invalid_url", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		svc := NewMockproxyTester(ctrl)
		svc.EXPECT().Test(gomock.Any(), "bad").Return(time.Duration(0), entity.ErrValidationProxyURL)

		res, err := New(svc).ProxyTest(context.Background(), &oas.ProxyTestReq{URL: "bad"})
		require.NoError(t, err)
		require.Equal(t, &oas.ProxyTestBadRequest{ErrMessage: MsgInvalidURL}, res)
	})

	t.Run("unreachable", func(t *testing.T) {
		t.Parallel()

		ctrl := gomock.NewController(t)
		svc := NewMockproxyTester(ctrl)
		svc.EXPECT().Test(gomock.Any(), "socks5://127.0.0.1:19999").Return(time.Duration(0), errors.New("dial tcp 127.0.0.1:19999: connection refused"))

		res, err := New(svc).ProxyTest(context.Background(), &oas.ProxyTestReq{URL: "socks5://127.0.0.1:19999"})
		require.NoError(t, err)
		require.Equal(t, &oas.ProxyTestBadRequest{ErrMessage: MsgUnreachable + "connection refused"}, res)
	})
}
