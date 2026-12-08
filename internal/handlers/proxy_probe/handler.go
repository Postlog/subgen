// Package proxy_probe implements the proxyTest operation (POST /admin/api/proxies/test) —
// a read-only reachability/handshake check of a proxy URL before or after saving.
package proxy_probe

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/netproxy"
	"github.com/postlog/subgen/internal/oas"
)

// User-facing messages.
const (
	MsgInvalidURL  = "Proxy URL must use http://, https://, socks5://, or socks5h:// with a valid host (and port for SOCKS5)"
	MsgUnreachable = "Could not reach proxy: "
)

// Handler probes an outbound proxy URL via the proxies service.
type Handler struct {
	svc proxyTester
}

// New builds the handler.
func New(svc proxyTester) *Handler { return &Handler{svc: svc} }

// ProxyTest implements oas.Handler.
func (h *Handler) ProxyTest(ctx context.Context, req *oas.ProxyTestReq) (oas.ProxyTestRes, error) {
	rawURL, err := netproxy.ComposeURL(req.URL, req.Username.Or(""), req.Password.Or(""))
	if err != nil {
		return &oas.ProxyTestBadRequest{ErrMessage: MsgInvalidURL}, nil
	}

	latency, err := h.svc.Test(ctx, rawURL)
	if err != nil {
		if errors.Is(err, entity.ErrValidationProxyURL) {
			return &oas.ProxyTestBadRequest{ErrMessage: MsgInvalidURL}, nil
		}

		return &oas.ProxyTestBadRequest{ErrMessage: MsgUnreachable + trimDetail(err)}, nil
	}

	return &oas.MessageResponse{Message: fmt.Sprintf("Proxy reachable (%d ms)", latency.Milliseconds())}, nil
}

func trimDetail(err error) string {
	msg := err.Error()
	if i := strings.LastIndex(msg, ": "); i >= 0 && i+2 < len(msg) {
		return msg[i+2:]
	}

	return msg
}
