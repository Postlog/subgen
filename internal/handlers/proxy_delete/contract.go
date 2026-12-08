//go:generate go tool mockgen -source=contract.go -destination contract_mocks.go -package proxy_delete
package proxy_delete

import "context"

type proxiesService interface {
	Delete(ctx context.Context, id int64) error
}
