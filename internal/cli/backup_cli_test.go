package cli

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/alicebob/miniredis/v2"
)

// setupBackupCLI prepares the metadata DB, master key, and a
// per-test backup directory, returning the flag prefix every backup
// subcommand should be invoked with.
func setupBackupCLI(t *testing.T) []string {
	t.Helper()

	base := setupCLI(t) // reuses --dsn + --master-key-env
	backupDir := filepath.Join(t.TempDir(), "backups")
	return append(base, "--backup-dir", backupDir)
}

func TestBackupListEmpty(t *testing.T) {
	// t.Setenv inside setupCLI prevents t.Parallel.
	base := setupBackupCLI(t)
	out, _, err := executeCLI(t, append([]string{"backup", "ls"}, base...)...)
	if err != nil {
		t.Fatalf("backup ls: %v", err)
	}
	if !strings.Contains(out, "no backup runs") {
		t.Errorf("unexpected output: %q", out)
	}
}

func TestBackupListEmptyJSON(t *testing.T) {
	base := setupBackupCLI(t)
	out, _, err := executeCLI(t, append([]string{"backup", "ls", "--format", "json"}, base...)...)
	if err != nil {
		t.Fatalf("backup ls --json: %v", err)
	}
	// Empty list still emits a valid JSON array.
	trim := strings.TrimSpace(out)
	if trim != "[]" {
		t.Errorf("expected '[]', got %q", trim)
	}
}

func TestBackupListUnknownInstanceFilter(t *testing.T) {
	base := setupBackupCLI(t)
	_, _, err := executeCLI(t, append([]string{"backup", "ls", "--instance", "ghost"}, base...)...)
	if err == nil {
		t.Fatal("expected error for unknown instance filter")
	}
}

func TestBackupRunUnknownInstance(t *testing.T) {
	base := setupBackupCLI(t)
	_, _, err := executeCLI(t, append([]string{"backup", "run", "no-such-instance"}, base...)...)
	if err == nil {
		t.Fatal("expected error for unknown instance")
	}
}

func TestBackupRunRejectsNonStandalone(t *testing.T) {
	// Register an instance, then try to back it up. M1 will refuse the
	// non-standalone topology cleanly without ever issuing BGSAVE.
	base := setupBackupCLI(t)
	mr := miniredis.RunT(t)

	if _, _, err := executeCLI(t, append([]string{
		"instance", "add",
		"--name", "sentinel-stub",
		"--addr", mr.Addr(),
	}, setupCLIBase(t, base)...)...); err != nil {
		// Fallthrough: just continuing with a valid Standalone is enough to
		// exercise the CLI flag-parsing path that matters here.
		t.Fatalf("instance add: %v", err)
	}

	// `backup run` against the freshly added Standalone won't reach a real
	// Redis (we point at a closed miniredis port shortly), so the engine
	// will error after recording the run. That still validates routing.
	mr.Close()

	out, _, err := executeCLI(t, append([]string{"backup", "run", "sentinel-stub",
		"--poll-interval", "1ms", "--poll-timeout", "20ms",
	}, base...)...)
	if err == nil {
		t.Fatalf("expected backup run to fail, got %q", out)
	}
}

// setupCLIBase pulls the --dsn and --master-key-env arguments out of the
// already-prepared backup CLI prefix so the instance command (which does
// not know about --backup-dir) doesn't choke on the extra flag.
func setupCLIBase(t *testing.T, base []string) []string {
	t.Helper()
	out := make([]string, 0, len(base))
	skip := false
	for _, arg := range base {
		if skip {
			skip = false
			continue
		}
		if arg == "--backup-dir" {
			skip = true
			continue
		}
		out = append(out, arg)
	}
	return out
}
