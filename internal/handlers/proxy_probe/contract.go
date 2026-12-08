//go:generate go tool mockgen -source=contract.go -destination contract_mocks.go -package proxy_probe
package proxy_probe

import (
	"context"
	"time"
)

type proxyTester interface {
	Test(ctx context.Context, rawURL string) (time.Duration, error)
}
