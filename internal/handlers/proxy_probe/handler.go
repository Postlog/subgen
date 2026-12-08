// Package proxy_probe implements the proxyTest operation (POST /admin/api/proxies/test) —
// a read-only reachability/handshake check of a proxy URL before or after saving.
package proxy_probe

import (
	"context"
	"errors"
	"fmt"
	"net/url"

	"github.com/postlog/subgen/internal/entity"
	"github.com/postlog/subgen/internal/oas"
)

// User-facing messages.
const (
	MsgInvalidURL       = "Proxy URL must use http://, https://, socks5://, or socks5h:// with a valid host and port (port required for SOCKS5)"
	MsgPasswordRequired = "Changing the proxy address requires entering the password to test"
	MsgNotFound         = "Proxy not found"
	MsgUnreachable      = "Could not reach proxy: "
)

// Handler probes an outbound proxy URL via the proxies service.
type Handler struct {
	svc proxiesService
}

// New builds the handler.
func New(svc proxiesService) *Handler { return &Handler{svc: svc} }

// ProxyTest implements oas.Handler.
func (h *Handler) ProxyTest(ctx context.Context, req *oas.ProxyTestReq) (oas.ProxyTestRes, error) {
	id := req.ID.Or(0)
	keepSavedPassword := id > 0 && !req.Password.Set

	rawURL, err := h.svc.ComposeURLForProxy(ctx, id, req.URL, req.Username.Or(""), req.Password.Or(""), keepSavedPassword)
	if err != nil {
		switch {
		case errors.Is(err, entity.ErrValidationProxyPasswordRequired):
			return &oas.ProxyTestBadRequest{ErrMessage: MsgPasswordRequired}, nil
		case errors.Is(err, entity.ErrProxyNotFound):
			return &oas.ProxyTestBadRequest{ErrMessage: MsgNotFound}, nil
		default:
			return &oas.ProxyTestBadRequest{ErrMessage: MsgInvalidURL}, nil
		}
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
	var uErr *url.Error
	if errors.As(err, &uErr) {
		err = uErr.Err
	}

	return err.Error()
}
