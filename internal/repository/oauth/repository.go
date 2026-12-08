// Package oauth persists MCP OAuth 2.1 clients, single-use authorization codes,
// and rotating refresh token families in SQLite. Only SHA-256 hashes of secrets,
// codes, and refresh tokens are ever written to the database.
package oauth

import (
	"context"
	"database/sql"
	"fmt"
)

const (
	// maxRegisteredClients caps DCR client rows so unauthenticated registration
	// cannot exhaust SQLite storage.
	maxRegisteredClients = 200
	// unusedClientTTLSec evicts DCR clients that never completed an authorization
	// exchange after 30 minutes (short window prevents 24h registration DoS).
	unusedClientTTLSec = 30 * 60
	// expiredCodeGraceSec keeps recently-used/expired codes briefly so replay attempts
	// are still caught and revoke the associated token family.
	expiredCodeGraceSec = 3600
	// staleTokenRetentionSec removes long-expired or revoked refresh tokens during GC.
	staleTokenRetentionSec = 7 * 24 * 3600
)

// Repository manages mcp_oauth_* tables in SQLite.
type Repository struct {
	db *sql.DB
}

// New builds an OAuth repository over the shared database handle.
func New(db *sql.DB) *Repository { return &Repository{db: db} }

// withImmediateTx runs fn inside a SQLite BEGIN IMMEDIATE transaction on a dedicated
// connection so write-intent locks are acquired up front without SQLITE_BUSY upgrades.
func (r *Repository) withImmediateTx(ctx context.Context, fn func(conn *sql.Conn) error) error {
	conn, err := r.db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("oauth db conn: %w", err)
	}

	defer func() { _ = conn.Close() }()

	if _, err := conn.ExecContext(ctx, `BEGIN IMMEDIATE`); err != nil {
		return fmt.Errorf("oauth begin immediate: %w", err)
	}

	committed := false

	defer func() {
		if !committed {
			_, _ = conn.ExecContext(context.WithoutCancel(ctx), `ROLLBACK`)
		}
	}()

	if err := fn(conn); err != nil {
		return err
	}

	if _, err := conn.ExecContext(ctx, `COMMIT`); err != nil {
		return fmt.Errorf("oauth commit: %w", err)
	}

	committed = true

	return nil
}
