//go:generate go tool mockgen -source=contract.go -destination contract_mocks.go -package proxy_probe
package proxy_probe

import (
	"context"
	"time"
)

type proxiesService interface {
	ComposeURLForProxy(ctx context.Context, id int64, rawURL, username, password string, keepSavedPassword bool) (string, error)
	Test(ctx context.Context, rawURL string) (time.Duration, error)
}
