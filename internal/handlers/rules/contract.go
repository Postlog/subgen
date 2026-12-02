//go:generate go tool mockgen -source=contract.go -destination contract_mocks.go -package rules
package rules

import "context"

// rulesetMirror serves mirrored rule-provider files from memory.
type rulesetMirror interface {
	Get(ctx context.Context, file string, configID int64) ([]byte, error)
}
