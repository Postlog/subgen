// Package status provides read-only aggregate counters over the subgen SQLite store
// for health/diagnostics inspection (e.g. the get_status MCP tool).
package status

import "database/sql"

// Repository reads aggregate service status metrics from SQLite.
type Repository struct {
	db *sql.DB
}

// New builds a status repository over the shared database handle.
func New(db *sql.DB) *Repository { return &Repository{db: db} }
