package cli

import (
	"path/filepath"
	"strings"
	"testing"
)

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

	up, _, err := executeCLI(t, "migrate", "up", "--dsn", dsn)
	if err != nil {
		t.Fatalf("migrate up: %v", err)
	}
	if !strings.Contains(up, "migrated 0 → 1") {
		t.Errorf("expected 'migrated 0 → 1', got %q", up)
	}

	// Second invocation is a no-op.
	upAgain, _, err := executeCLI(t, "migrate", "up", "--dsn", dsn)
	if err != nil {
		t.Fatalf("migrate up (no-op): %v", err)
	}
	if !strings.Contains(upAgain, "already at version 1") {
		t.Errorf("expected idempotent message, got %q", upAgain)
	}

	st, _, err := executeCLI(t, "migrate", "status", "--dsn", dsn)
	if err != nil {
		t.Fatalf("migrate status: %v", err)
	}
	if !strings.Contains(st, "version 1") {
		t.Errorf("expected 'version 1', got %q", st)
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
	if !strings.Contains(out, "rolled back from version 1 to 0") {
		t.Errorf("unexpected down output: %q", out)
	}
}
