// Package routing is the repository for the mihomo config: ordered routing
// rules, proxy-groups (+ members), rule-providers and free-form settings — the
// mihomo_* tables. One public method per file.
package routing

import (
	"context"
	"database/sql"
)

// Repository accesses the mihomo_routing_rules, mihomo_proxy_groups,
// mihomo_proxy_group_members, mihomo_rule_providers and mihomo_settings tables.
type Repository struct {
	db *sql.DB
	profileReader
}

// New builds a routing repository over the given database handle.
func New(db *sql.DB) *Repository { return &Repository{db: db, profileReader: profileReader{db: db}} }

// profileReader shares the profile queries between standalone admin reads and
// the single read transaction used for subscription delivery.
type profileReader struct {
	db interface {
		QueryContext(context.Context, string, ...any) (*sql.Rows, error)
		QueryRowContext(context.Context, string, ...any) *sql.Row
	}
}
