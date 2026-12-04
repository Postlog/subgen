//go:generate go tool mockgen -source=contract.go -destination contract_mocks.go -package rules
package rules

import (
	"context"
	"io"
)

// rulesetMirror serves mirrored rule-provider files from disk.
type rulesetMirror interface {
	Get(ctx context.Context, file string, configID int64) (io.ReadCloser, error)
}
