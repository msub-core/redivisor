package store

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"

	"github.com/golang-migrate/migrate/v4"
	migratesqlite "github.com/golang-migrate/migrate/v4/database/sqlite"
	"github.com/golang-migrate/migrate/v4/source/iofs"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// MigrationsFS exposes the embedded migration files so other packages (or
// tests) can list or inspect them without touching the filesystem.
func MigrationsFS() fs.FS {
	sub, err := fs.Sub(migrationsFS, "migrations")
	if err != nil {
		// Unreachable: the directory is statically embedded.
		panic(fmt.Errorf("store: build migrations sub-FS: %w", err))
	}
	return sub
}

// MigrationStatus is a snapshot of the migration state of a Store.
type MigrationStatus struct {
	// Version is the most recently applied migration number. Zero
	// means "no migrations have been applied yet."
	Version uint
	// Dirty is true when the previous migration attempt did not finish
	// cleanly. The operator must resolve this before further migrations
	// can run.
	Dirty bool
}

// Up applies every pending migration in order. It is safe to call on an
// already-up-to-date database.
func (s *Store) Up(ctx context.Context) error {
	return s.withMigrator(ctx, func(m *migrate.Migrate) error {
		err := m.Up()
		if err != nil && !errors.Is(err, migrate.ErrNoChange) {
			return fmt.Errorf("store: migrate up: %w", err)
		}
		return nil
	})
}

// Down rolls back every applied migration. Intended for development and
// disaster recovery; the CLI guards production use with a confirmation
// prompt.
func (s *Store) Down(ctx context.Context) error {
	return s.withMigrator(ctx, func(m *migrate.Migrate) error {
		err := m.Down()
		if err != nil && !errors.Is(err, migrate.ErrNoChange) {
			return fmt.Errorf("store: migrate down: %w", err)
		}
		return nil
	})
}

// Status reports the current migration version (and dirty flag).
func (s *Store) Status(ctx context.Context) (MigrationStatus, error) {
	var status MigrationStatus
	err := s.withMigrator(ctx, func(m *migrate.Migrate) error {
		version, dirty, err := m.Version()
		switch {
		case errors.Is(err, migrate.ErrNilVersion):
			// No migrations applied yet — leave zero value.
			return nil
		case err != nil:
			return fmt.Errorf("store: migrate version: %w", err)
		}
		status = MigrationStatus{Version: version, Dirty: dirty}
		return nil
	})
	return status, err
}

// withMigrator builds a *migrate.Migrate bound to the embedded sources
// and the store's driver, runs fn, and tears everything down. The
// migrator opens its own database handle internally, which is why we
// have to recreate it per call.
func (s *Store) withMigrator(_ context.Context, fn func(*migrate.Migrate) error) error {
	if s == nil || s.db == nil {
		return errors.New("store: not open")
	}

	src, err := iofs.New(migrationsFS, "migrations")
	if err != nil {
		return fmt.Errorf("store: build migration source: %w", err)
	}

	switch s.driver {
	case DriverSQLite:
		drv, err := migratesqlite.WithInstance(s.db, &migratesqlite.Config{})
		if err != nil {
			return fmt.Errorf("store: build sqlite migrate driver: %w", err)
		}
		m, err := migrate.NewWithInstance("iofs", src, "sqlite", drv)
		if err != nil {
			return fmt.Errorf("store: assemble migrator: %w", err)
		}
		// The driver/source are owned by the migrator; don't close them
		// here. The DB stays open across calls.
		return fn(m)

	default:
		return fmt.Errorf("store: migrations not supported for driver %q", s.driver)
	}
}
