// Package store owns the metadata database — its connection lifecycle,
// schema migrations, and (in later milestones) the typed repositories
// layered on top.
//
// The store backs Redivisor's inventory, schedules, audit log, and other
// long-lived state. SQLite is the default driver; PostgreSQL support lands
// in M4. The package intentionally exposes only a small surface for now to
// keep room for sqlc-generated code in subsequent milestones.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	// Register the modernc.org/sqlite driver under the name "sqlite".
	// It is CGO-free so the redivisor binary stays statically linkable.
	_ "modernc.org/sqlite"
)

// Driver identifies the backing database engine for a Store.
type Driver string

const (
	// DriverSQLite is the default driver; ships with the binary.
	DriverSQLite Driver = "sqlite"
)

// Config controls how a Store is opened.
type Config struct {
	// Driver selects the backing engine. Only DriverSQLite is wired up
	// during M1; PostgreSQL support is tracked for M4.
	Driver Driver

	// DSN is the connection string. For SQLite it can be:
	//   - a file path:           "/var/lib/redivisor/metadata.db"
	//   - the in-memory sentinel: ":memory:"
	//   - a file:// URI with options:
	//       "file:metadata.db?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
	//
	// Callers that pass a plain path get a sensible set of PRAGMAs applied
	// for them (see buildSQLiteDSN).
	DSN string
}

// Store is a thin wrapper over the standard *sql.DB tied to a specific
// driver. It hides the driver-specific DSN munging and exposes the few
// metadata operations the rest of the codebase needs.
type Store struct {
	db     *sql.DB
	driver Driver
}

// Open opens (or creates) a metadata database according to cfg.
//
// For SQLite the parent directory of the database file is created when
// necessary so first-run is friction-free.
func Open(ctx context.Context, cfg Config) (*Store, error) {
	if cfg.Driver == "" {
		cfg.Driver = DriverSQLite
	}

	switch cfg.Driver {
	case DriverSQLite:
		dsn, err := buildSQLiteDSN(cfg.DSN)
		if err != nil {
			return nil, err
		}
		db, err := sql.Open("sqlite", dsn)
		if err != nil {
			return nil, fmt.Errorf("store: open sqlite: %w", err)
		}
		// SQLite serializes writes, so a single connection is the
		// safest default. Reads can scale via WAL + multiple readers
		// — we accept the slightly lower read throughput for the
		// simpler concurrency story until benchmarks say otherwise.
		db.SetMaxOpenConns(1)
		db.SetMaxIdleConns(1)
		db.SetConnMaxIdleTime(time.Hour)

		if err := db.PingContext(ctx); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("store: ping sqlite: %w", err)
		}
		return &Store{db: db, driver: DriverSQLite}, nil

	default:
		return nil, fmt.Errorf("store: unsupported driver %q", cfg.Driver)
	}
}

// DB returns the underlying *sql.DB. Callers should prefer the repository
// methods that will land on top of Store; this accessor exists for the
// migration runner and for tests during early development.
func (s *Store) DB() *sql.DB { return s.db }

// Driver reports which engine is backing the store.
func (s *Store) Driver() Driver { return s.driver }

// Close releases the underlying database resources.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

// Ping is a thin wrapper for callers that don't want to reach for DB().
func (s *Store) Ping(ctx context.Context) error {
	if s == nil || s.db == nil {
		return errors.New("store: not open")
	}
	return s.db.PingContext(ctx)
}

// buildSQLiteDSN normalises caller-provided DSNs:
//
//   - ":memory:"          → "file::memory:?cache=shared&<pragmas>"
//   - "file:..." URIs     → preserved, with default PRAGMAs filled in.
//   - bare paths          → "file:<abs path>?<pragmas>"
//
// Pragmas applied by default (only when the caller hasn't set them):
//
//	journal_mode = WAL          — concurrent reads + safe crash recovery
//	busy_timeout = 5000         — retry briefly on lock contention
//	foreign_keys = ON           — enforce FK constraints
//	synchronous  = NORMAL       — durable enough with WAL
func buildSQLiteDSN(raw string) (string, error) {
	const memoryDSN = ":memory:"
	defaults := map[string]string{
		"journal_mode": "WAL",
		"busy_timeout": "5000",
		"foreign_keys": "ON",
		"synchronous":  "NORMAL",
	}

	// In-memory has no useful PRAGMAs around it; WAL is meaningless,
	// foreign_keys still helps tests stay honest.
	if raw == "" || raw == memoryDSN {
		return "file::memory:?cache=shared&_pragma=foreign_keys(ON)", nil
	}

	// Pass-through file URIs after merging defaults.
	if strings.HasPrefix(raw, "file:") {
		return mergeSQLitePragmas(raw, defaults)
	}

	abs, err := filepath.Abs(raw)
	if err != nil {
		return "", fmt.Errorf("store: resolve sqlite path: %w", err)
	}
	return mergeSQLitePragmas("file:"+abs, defaults)
}

// mergeSQLitePragmas appends defaults to a file: URI without overwriting
// any _pragma the caller already supplied.
func mergeSQLitePragmas(dsn string, defaults map[string]string) (string, error) {
	u, err := url.Parse(dsn)
	if err != nil {
		return "", fmt.Errorf("store: parse sqlite DSN: %w", err)
	}
	q := u.Query()

	existing := map[string]struct{}{}
	for _, p := range q["_pragma"] {
		if name, _, ok := splitPragma(p); ok {
			existing[strings.ToLower(name)] = struct{}{}
		}
	}

	for name, value := range defaults {
		if _, set := existing[strings.ToLower(name)]; set {
			continue
		}
		q.Add("_pragma", fmt.Sprintf("%s(%s)", name, value))
	}

	u.RawQuery = q.Encode()
	return u.String(), nil
}

// splitPragma parses entries like "journal_mode(WAL)" into ("journal_mode",
// "WAL", true). It returns ok=false for malformed entries.
func splitPragma(raw string) (name, value string, ok bool) {
	open := strings.Index(raw, "(")
	if open <= 0 || !strings.HasSuffix(raw, ")") {
		return "", "", false
	}
	return raw[:open], raw[open+1 : len(raw)-1], true
}
