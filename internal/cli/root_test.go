package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func executeCLI(t *testing.T, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	root := NewRootCommand()

	var outBuf, errBuf bytes.Buffer
	root.SetOut(&outBuf)
	root.SetErr(&errBuf)
	root.SetArgs(args)

	err = root.Execute()
	return outBuf.String(), errBuf.String(), err
}

func TestNoArgsShowsHelp(t *testing.T) {
	t.Parallel()

	out, _, err := executeCLI(t)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(out, "redivisor") {
		t.Errorf("help output missing 'redivisor': %q", out)
	}
	if !strings.Contains(out, "version") || !strings.Contains(out, "serve") {
		t.Errorf("help output should list subcommands, got: %q", out)
	}
}

func TestVersionTextOutput(t *testing.T) {
	t.Parallel()

	out, _, err := executeCLI(t, "version")
	if err != nil {
		t.Fatalf("version returned error: %v", err)
	}
	if !strings.HasPrefix(out, "redivisor ") {
		t.Errorf("expected text output to start with 'redivisor ', got %q", out)
	}
}

func TestVersionJSONOutput(t *testing.T) {
	t.Parallel()

	out, _, err := executeCLI(t, "version", "--json")
	if err != nil {
		t.Fatalf("version --json returned error: %v", err)
	}

	var got map[string]string
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("output is not valid JSON: %v\nraw: %s", err, out)
	}
	for _, key := range []string{"version", "commit", "build_date", "go_version", "os", "arch"} {
		if _, ok := got[key]; !ok {
			t.Errorf("missing JSON key %q in %q", key, out)
		}
	}
}

// TestServeRejectsMissingMasterKey ensures the serve command fails fast
// when no master key source is configured — rather than starting and
// only crashing on the first encrypt/decrypt. Functional happy-path
// tests live in serve_test.go (server_test.go covers lifecycle bits).
func TestServeRejectsMissingMasterKey(t *testing.T) {
	// t.Setenv cannot coexist with t.Parallel.
	t.Setenv("REDIVISOR_MISSING_TEST_KEY", "")
	_, _, err := executeCLI(t, "serve", "--dsn", ":memory:", "--master-key-env", "REDIVISOR_MISSING_TEST_KEY")
	if err == nil {
		t.Fatal("expected error when no master key is configured")
	}
}
