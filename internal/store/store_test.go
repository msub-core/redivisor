package store

import (
	"context"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// latestMigrationVersion counts the embedded *.up.sql files and returns
// the highest version number. Tests use it so adding a new migration
// does not require touching them.
func latestMigrationVersion(t *testing.T) uint {
	t.Helper()
	var n uint
	err := fs.WalkDir(MigrationsFS(), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".up.sql") {
			return nil
		}
		n++
		return nil
	})
	if err != nil {
		t.Fatalf("walk migrations: %v", err)
	}
	if n == 0 {
		t.Fatal("no migrations found")
	}
	return n
}

func openTestStore(t *testing.T) *Store {
	t.Helper()
	ctx := context.Background()

	// A file-backed SQLite database in t.TempDir keeps WAL semantics
	// realistic (in-memory SQLite ignores WAL).
	dsn := filepath.Join(t.TempDir(), "metadata.db")
	s, err := Open(ctx, Config{Driver: DriverSQLite, DSN: dsn})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestOpenAndPing(t *testing.T) {
	t.Parallel()

	s := openTestStore(t)
	if err := s.Ping(context.Background()); err != nil {
		t.Fatalf("Ping: %v", err)
	}
	if s.Driver() != DriverSQLite {
		t.Errorf("Driver() = %q, want %q", s.Driver(), DriverSQLite)
	}
}

func TestMigrationsUpStatusDown(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	s := openTestStore(t)

	// Initial status: no migrations applied yet.
	st, err := s.Status(ctx)
	if err != nil {
		t.Fatalf("Status (pre-up): %v", err)
	}
	if st.Version != 0 || st.Dirty {
		t.Fatalf("expected zero status, got %+v", st)
	}

	// Up — first run applies 0001.
	if err := s.Up(ctx); err != nil {
		t.Fatalf("Up: %v", err)
	}

	wantVersion := latestMigrationVersion(t)
	st, err = s.Status(ctx)
	if err != nil {
		t.Fatalf("Status (post-up): %v", err)
	}
	if st.Version != wantVersion || st.Dirty {
		t.Fatalf("expected version %d clean, got %+v", wantVersion, st)
	}

	// Up again — idempotent.
	if err := s.Up(ctx); err != nil {
		t.Fatalf("Up (idempotent): %v", err)
	}

	// The three M1 tables should exist.
	for _, table := range []string{"instances", "instance_credentials", "settings"} {
		var name string
		err := s.DB().QueryRowContext(
			ctx,
			"SELECT name FROM sqlite_master WHERE type='table' AND name = ?",
			table,
		).Scan(&name)
		if err != nil {
			t.Fatalf("expected table %q to exist: %v", table, err)
		}
	}

	// Down rolls everything back; status drops to zero.
	if err := s.Down(ctx); err != nil {
		t.Fatalf("Down: %v", err)
	}
	st, err = s.Status(ctx)
	if err != nil {
		t.Fatalf("Status (post-down): %v", err)
	}
	if st.Version != 0 || st.Dirty {
		t.Fatalf("expected zero status after Down, got %+v", st)
	}
}

func TestForeignKeysEnforced(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	s := openTestStore(t)
	if err := s.Up(ctx); err != nil {
		t.Fatalf("Up: %v", err)
	}

	// Inserting credentials for a non-existent instance must fail
	// because the FK constraint is enforced.
	_, err := s.DB().ExecContext(
		ctx,
		`INSERT INTO instance_credentials(instance_id, encrypted_blob, key_id, rotated_at)
		 VALUES (?, ?, ?, ?)`,
		"01JAZZZNOSUCHINSTANCE000000", []byte("ciphertext"), "k1", "2026-05-13T00:00:00Z",
	)
	if err == nil {
		t.Fatal("expected FK violation, got nil error")
	}
}

func TestBuildSQLiteDSN(t *testing.T) {
	t.Parallel()

	t.Run("empty maps to in-memory", func(t *testing.T) {
		got, err := buildSQLiteDSN("")
		if err != nil {
			t.Fatalf("buildSQLiteDSN(\"\"): %v", err)
		}
		want := "file::memory:?cache=shared&_pragma=foreign_keys(ON)"
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})

	t.Run("absolute path gets defaults", func(t *testing.T) {
		got, err := buildSQLiteDSN("/tmp/redivisor.db")
		if err != nil {
			t.Fatalf("buildSQLiteDSN: %v", err)
		}
		for _, want := range []string{
			"file:/tmp/redivisor.db",
			"journal_mode%28WAL%29",
			"foreign_keys%28ON%29",
			"busy_timeout%285000%29",
			"synchronous%28NORMAL%29",
		} {
			if !contains(got, want) {
				t.Errorf("expected DSN to contain %q, got %q", want, got)
			}
		}
	})

	t.Run("caller pragma overrides default", func(t *testing.T) {
		// If the caller already sets foreign_keys, we must not double it.
		got, err := buildSQLiteDSN("file:/tmp/x.db?_pragma=foreign_keys(OFF)")
		if err != nil {
			t.Fatalf("buildSQLiteDSN: %v", err)
		}
		if contains(got, "foreign_keys%28ON%29") {
			t.Errorf("caller pragma was overridden: %q", got)
		}
		if !contains(got, "foreign_keys%28OFF%29") {
			t.Errorf("caller pragma not preserved: %q", got)
		}
	})
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && indexOf(s, sub) >= 0
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
