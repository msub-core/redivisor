package cli

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lee101570/redivisor/internal/store"
)

func latestVersion(t *testing.T) int {
	t.Helper()
	var n int
	_ = fs.WalkDir(store.MigrationsFS(), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if strings.HasSuffix(path, ".up.sql") {
			n++
		}
		return nil
	})
	if n == 0 {
		t.Fatal("no migrations found")
	}
	return n
}

func TestMigrateStatusEmptyDatabase(t *testing.T) {
	t.Parallel()

	dsn := filepath.Join(t.TempDir(), "metadata.db")
	out, _, err := executeCLI(t, "migrate", "status", "--dsn", dsn)
	if err != nil {
		t.Fatalf("migrate status: %v", err)
	}
	if !strings.Contains(out, "no migrations applied yet") {
		t.Errorf("unexpected output: %q", out)
	}
}

func TestMigrateUpThenStatus(t *testing.T) {
	t.Parallel()

	dsn := filepath.Join(t.TempDir(), "metadata.db")
	want := latestVersion(t)
	wantSummary := fmt.Sprintf("migrated 0 → %d", want)
	wantVersion := fmt.Sprintf("version %d", want)

	up, _, err := executeCLI(t, "migrate", "up", "--dsn", dsn)
	if err != nil {
		t.Fatalf("migrate up: %v", err)
	}
	if !strings.Contains(up, wantSummary) {
		t.Errorf("expected %q, got %q", wantSummary, up)
	}

	// Second invocation is a no-op.
	upAgain, _, err := executeCLI(t, "migrate", "up", "--dsn", dsn)
	if err != nil {
		t.Fatalf("migrate up (no-op): %v", err)
	}
	if !strings.Contains(upAgain, "already at "+wantVersion) {
		t.Errorf("expected idempotent message at %q, got %q", wantVersion, upAgain)
	}

	st, _, err := executeCLI(t, "migrate", "status", "--dsn", dsn)
	if err != nil {
		t.Fatalf("migrate status: %v", err)
	}
	if !strings.Contains(st, wantVersion) {
		t.Errorf("expected %q, got %q", wantVersion, st)
	}
}

func TestMigrateDownRequiresYes(t *testing.T) {
	t.Parallel()

	dsn := filepath.Join(t.TempDir(), "metadata.db")
	if _, _, err := executeCLI(t, "migrate", "up", "--dsn", dsn); err != nil {
		t.Fatalf("migrate up: %v", err)
	}

	if _, _, err := executeCLI(t, "migrate", "down", "--dsn", dsn); err == nil {
		t.Fatal("expected error without --yes")
	}

	out, _, err := executeCLI(t, "migrate", "down", "--dsn", dsn, "--yes")
	if err != nil {
		t.Fatalf("migrate down --yes: %v", err)
	}
	wantDown := fmt.Sprintf("rolled back from version %d to 0", latestVersion(t))
	if !strings.Contains(out, wantDown) {
		t.Errorf("expected %q, got %q", wantDown, out)
	}
}
