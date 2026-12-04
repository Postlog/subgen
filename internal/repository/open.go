// Package repository opens connections to the shared SQLite store.
package repository

import (
	"context"
	"database/sql"
	"fmt"

	_ "modernc.org/sqlite" // pure-Go driver (builds with CGO_ENABLED=0)
)

// Open connects to SQLite using the shared connection settings. The caller owns the handle.
func Open(ctx context.Context, path string) (*sql.DB, error) {
	// Connection PRAGMAs live in the DSN (applied per connection): WAL for concurrent
	// reads, foreign_keys ON for FK enforcement, busy_timeout to ride out brief locks.
	// They are here (not in a migration) because PRAGMA journal_mode can't run inside the
	// transactions the migration runner wraps each file in.
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)")
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}

	db.SetMaxOpenConns(1) // SQLite: serialize writes, avoid "database is locked"

	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("connect to sqlite: %w", err)
	}

	return db, nil
}
