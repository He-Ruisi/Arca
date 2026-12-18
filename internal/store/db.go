package store

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	"arca/docs"
	"arca/internal/config"
	_ "modernc.org/sqlite"
)

const dbFileName = "arca.db"

// Store wraps a pure-Go SQLite connection and executes schema migrations on open.
type Store struct {
	db *sql.DB
}

// OpenDefault opens the Arca SQLite database inside the user's Arca data directory.
func OpenDefault() (*Store, error) {
	dir, err := config.AppDirWithError()
	if err != nil {
		return nil, err
	}
	return Open(filepath.Join(dir, dbFileName))
}

// Open opens (or creates) a SQLite database at dbPath, configures WAL/foreign keys,
// and applies docs/schema.sql idempotently.
func Open(dbPath string) (*Store, error) {
	if dbPath != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
			return nil, fmt.Errorf("create db directory: %w", err)
		}
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	// SQLite handles concurrent readers well under WAL, while single writer connection
	// prevents SQLITE_BUSY errors inside the desktop process.
	db.SetMaxOpenConns(1)

	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}

	pragmas := []string{
		"PRAGMA journal_mode = WAL;",
		"PRAGMA foreign_keys = ON;",
		"PRAGMA busy_timeout = 5000;",
	}
	for _, p := range pragmas {
		if _, err := db.Exec(p); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("apply pragma %q: %w", p, err)
		}
	}

	if _, err := db.Exec(docs.SchemaSQL); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("apply schema migration: %w", err)
	}

	return &Store{db: db}, nil
}

// Close closes the underlying SQLite database handle.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

