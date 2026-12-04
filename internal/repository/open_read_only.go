package repository

import (
	"database/sql"
	"net/url"
	"path/filepath"
)

// OpenReadOnly accesses the migrated catalog without creating a database or applying migrations.
func OpenReadOnly(path string) (*sql.DB, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}

	dsn := url.URL{Scheme: "file", Path: absolute, RawQuery: "mode=ro&_pragma=busy_timeout(5000)"}

	return sql.Open("sqlite", dsn.String())
}
