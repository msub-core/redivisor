package cli

import (
	"crypto/rand"
	"encoding/base64"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alicebob/miniredis/v2"
)

// setupCLI prepares a tempdir-backed metadata DB and an in-process master
// key. The returned `args` prefix injects the standard flags so test
// invocations stay terse.
func setupCLI(t *testing.T) []string {
	t.Helper()

	dsn := filepath.Join(t.TempDir(), "metadata.db")

	key := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		t.Fatalf("rand: %v", err)
	}
	t.Setenv("REDIVISOR_TEST_KEY", base64.StdEncoding.EncodeToString(key))

	return []string{
		"--dsn", dsn,
		"--master-key-env", "REDIVISOR_TEST_KEY",
	}
}

func TestInstanceAddListTestRemoveFlow(t *testing.T) {
	// t.Setenv is incompatible with t.Parallel.
	base := setupCLI(t)
	mr := miniredis.RunT(t)

	// add
	out, _, err := executeCLI(t, append([]string{"instance", "add",
		"--name", "primary",
		"--addr", mr.Addr(),
		"--tag", "test", "--tag", "miniredis",
	}, base...)...)
	if err != nil {
		t.Fatalf("instance add: %v", err)
	}
	if !strings.Contains(out, "registered primary") {
		t.Fatalf("unexpected add output: %q", out)
	}

	// ls (table)
	out, _, err = executeCLI(t, append([]string{"instance", "ls"}, base...)...)
	if err != nil {
		t.Fatalf("instance ls: %v", err)
	}
	for _, want := range []string{"primary", "standalone", mr.Addr(), "test,miniredis"} {
		if !strings.Contains(out, want) {
			t.Errorf("ls output missing %q: %q", want, out)
		}
	}

	// ls --format=json
	jsonOut, _, err := executeCLI(t, append([]string{"instance", "ls", "--format", "json"}, base...)...)
	if err != nil {
		t.Fatalf("instance ls --json: %v", err)
	}
	if !strings.HasPrefix(strings.TrimSpace(jsonOut), "[") {
		t.Errorf("ls --json output should be a JSON array, got %q", jsonOut)
	}

	// test (probe)
	out, _, err = executeCLI(t, append([]string{"instance", "test", "primary"}, base...)...)
	if err != nil {
		t.Fatalf("instance test: %v", err)
	}
	if !strings.Contains(out, "ping:           PONG") {
		t.Errorf("test output missing ping: %q", out)
	}

	// rm without --yes is refused
	if _, _, err := executeCLI(t, append([]string{"instance", "rm", "primary"}, base...)...); err == nil {
		t.Fatal("instance rm without --yes should fail")
	}

	// rm --yes
	out, _, err = executeCLI(t, append([]string{"instance", "rm", "primary", "--yes"}, base...)...)
	if err != nil {
		t.Fatalf("instance rm --yes: %v", err)
	}
	if !strings.Contains(out, "removed primary") {
		t.Errorf("unexpected rm output: %q", out)
	}

	// ls is empty afterwards
	out, _, err = executeCLI(t, append([]string{"instance", "ls"}, base...)...)
	if err != nil {
		t.Fatalf("instance ls (post-rm): %v", err)
	}
	if !strings.Contains(out, "no instances registered") {
		t.Errorf("expected empty list message, got %q", out)
	}
}

func TestInstanceAddRejectsDuplicateName(t *testing.T) {
	base := setupCLI(t)
	mr := miniredis.RunT(t)

	args := append([]string{"instance", "add",
		"--name", "duplicate",
		"--addr", mr.Addr(),
	}, base...)
	if _, _, err := executeCLI(t, args...); err != nil {
		t.Fatalf("first add: %v", err)
	}
	if _, _, err := executeCLI(t, args...); err == nil {
		t.Fatal("expected duplicate-name error")
	}
}

func TestInstancePasswordStdin(t *testing.T) {
	base := setupCLI(t)
	mr := miniredis.RunT(t)
	mr.RequireAuth("hunter2")

	// executeCLI doesn't wire up stdin, so build the root command directly.
	root := NewRootCommand()
	root.SetIn(strings.NewReader("hunter2\n"))
	root.SetOut(io.Discard)
	root.SetErr(io.Discard)
	root.SetArgs(append([]string{"instance", "add",
		"--name", "secured",
		"--addr", mr.Addr(),
		"--password-stdin",
	}, base...))
	if err := root.Execute(); err != nil {
		t.Fatalf("add with --password-stdin: %v", err)
	}

	// Probe must succeed because the password round-tripped.
	out, _, err := executeCLI(t, append([]string{"instance", "test", "secured"}, base...)...)
	if err != nil {
		t.Fatalf("instance test: %v", err)
	}
	if !strings.Contains(out, "ping:           PONG") {
		t.Errorf("probe failed: %q", out)
	}
}

func TestInstanceTestUnknownName(t *testing.T) {
	base := setupCLI(t)
	_, _, err := executeCLI(t, append([]string{"instance", "test", "no-such-instance"}, base...)...)
	if err == nil {
		t.Fatal("expected error for unknown instance")
	}
}

func TestLooksLikeULID(t *testing.T) {
	t.Parallel()
	cases := map[string]bool{
		"":                            false,
		"abc":                         false,
		"01HZZZZZZZZZZZZZZZZZZZZZZZ":  true,
		"01HZZZZZZZZZZZZZZZZZZZZZZ":   false, // 25 chars
		"01HZZZZZZZZZZZZZZZZZZZZZZZZ": false, // 27 chars
		"primary":                     false,
		"01HZZZZZZZZ-ZZZZZZZZZZZZZZ":  false, // contains dash
	}
	for in, want := range cases {
		if got := looksLikeULID(in); got != want {
			t.Errorf("looksLikeULID(%q) = %v, want %v", in, got, want)
		}
	}
}
