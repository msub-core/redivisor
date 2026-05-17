package cli

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lee101570/redivisor/internal/store"
)

// seedBootstrapCompleted opens the metadata DB at dsn, applies
// migrations, and writes a completed_at row to settings so the
// bootstrap gate lets requests through. Used by tests that don't care
// about the wizard flow itself.
func seedBootstrapCompleted(t *testing.T, dsn string) {
	t.Helper()
	ctx := context.Background()

	s, err := store.Open(ctx, store.Config{Driver: store.DriverSQLite, DSN: dsn})
	if err != nil {
		t.Fatalf("seed: store.Open: %v", err)
	}
	defer s.Close()
	if err := s.Up(ctx); err != nil {
		t.Fatalf("seed: Up: %v", err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err := s.DB().ExecContext(ctx,
		`INSERT INTO settings(key, value_json, updated_at) VALUES (?, ?, ?)`,
		"bootstrap.completed_at", now, now,
	); err != nil {
		t.Fatalf("seed: insert: %v", err)
	}
}

// pickFreePort asks the OS for an ephemeral TCP port.
func pickFreePort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	addr := l.Addr().String()
	_ = l.Close()
	return addr
}

// waitForServer polls addr until it accepts a connection or the deadline
// passes. The serve goroutine flips /readyz to true via ReadyHook before
// ListenAndServe blocks, so this poll converges quickly.
func waitForServer(t *testing.T, addr string, deadline time.Duration) {
	t.Helper()
	until := time.Now().Add(deadline)
	for {
		conn, err := net.DialTimeout("tcp", addr, 200*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return
		}
		if time.Now().After(until) {
			t.Fatalf("server never came up at %s: %v", addr, err)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestServeHealthVersionAndShutdown(t *testing.T) {
	// t.Setenv prohibits t.Parallel.
	dsn := filepath.Join(t.TempDir(), "metadata.db")

	key := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		t.Fatalf("rand: %v", err)
	}
	t.Setenv("REDIVISOR_SERVE_TEST_KEY", base64.StdEncoding.EncodeToString(key))

	// Pre-complete bootstrap so /api/v1/* is reachable. The actual
	// bootstrap flow is exercised by setup_test.go in internal/api.
	seedBootstrapCompleted(t, dsn)

	addr := pickFreePort(t)
	root := NewRootCommand()
	root.SetOut(io.Discard)
	root.SetErr(io.Discard)
	root.SetArgs([]string{
		"serve",
		"--addr", addr,
		"--dsn", dsn,
		"--master-key-env", "REDIVISOR_SERVE_TEST_KEY",
		"--backup-dir", filepath.Join(t.TempDir(), "backups"),
		"--log-level", "error",
		"--shutdown-timeout", "2s",
	})

	ctx, cancel := context.WithCancel(context.Background())
	root.SetContext(ctx)

	done := make(chan error, 1)
	go func() { done <- root.Execute() }()

	waitForServer(t, addr, 3*time.Second)

	// /healthz is always OK once the listener is up.
	resp, err := http.Get("http://" + addr + "/healthz")
	if err != nil {
		t.Fatalf("GET /healthz: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Errorf("/healthz status = %d, want 200", resp.StatusCode)
	}
	_ = resp.Body.Close()

	// /readyz needs the ReadyHook to have fired AND the metadata store
	// to be pingable.
	if err := awaitReady(t, addr, 2*time.Second); err != nil {
		t.Fatalf("/readyz never went green: %v", err)
	}

	// /api/v1/version returns build metadata in the standard envelope.
	resp, err = http.Get("http://" + addr + "/api/v1/version")
	if err != nil {
		t.Fatalf("GET /api/v1/version: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("version status = %d body=%s", resp.StatusCode, body)
	}
	var payload struct {
		Data map[string]any `json:"data"`
		Meta struct {
			RequestID string `json:"request_id"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("decode: %v\n%s", err, body)
	}
	if _, ok := payload.Data["version"]; !ok {
		t.Errorf("expected 'version' in payload, got %v", payload.Data)
	}
	if payload.Meta.RequestID == "" {
		t.Errorf("expected request_id in envelope meta")
	}

	// Unknown API route returns 404 via envelope. Unknown non-API
	// routes are handled by the SPA — they get the dashboard
	// index.html so React Router can decide what to do — so we
	// assert specifically on the /api/v1 namespace here.
	resp, _ = http.Get("http://" + addr + "/api/v1/no/such")
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("unknown API route status = %d", resp.StatusCode)
	}

	// Shut down via ctx cancellation.
	cancel()
	select {
	case err := <-done:
		if err != nil && !errors.Is(err, context.Canceled) {
			t.Errorf("Execute returned %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Execute did not return after cancel")
	}
}

func TestEnsureWritableDirCreatesAndProbes(t *testing.T) {
	t.Parallel()

	// Happy path: missing directory gets created and survives the probe.
	dir := filepath.Join(t.TempDir(), "nested", "fresh")
	if err := ensureWritableDir("--data-dir", dir); err != nil {
		t.Fatalf("expected creation to succeed: %v", err)
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		t.Fatalf("expected directory to exist, got info=%v err=%v", info, err)
	}

	// Sad path: a regular file at the target should yield a clear
	// "not writable / not a directory" style error, with the offending
	// flag name in the message.
	filePath := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(filePath, []byte("x"), 0o600); err != nil {
		t.Fatalf("seed file: %v", err)
	}
	err = ensureWritableDir("--backup-dir", filePath)
	if err == nil {
		t.Fatal("expected error for file-instead-of-dir")
	}
	if !strings.Contains(err.Error(), "--backup-dir") {
		t.Errorf("error %q should mention the flag name", err)
	}
}

func TestEnsureWritableDirRejectsEmpty(t *testing.T) {
	t.Parallel()
	if err := ensureWritableDir("--data-dir", ""); err == nil {
		t.Error("expected error for empty path")
	}
}

func TestPathPingerReportsState(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	dir := t.TempDir()
	if err := (pathPinger(dir)).Ping(ctx); err != nil {
		t.Errorf("expected ok for existing dir, got %v", err)
	}

	missing := filepath.Join(dir, "gone")
	if err := (pathPinger(missing)).Ping(ctx); err == nil {
		t.Error("expected error for missing dir")
	}

	notDir := filepath.Join(dir, "file")
	if err := os.WriteFile(notDir, []byte{}, 0o600); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if err := (pathPinger(notDir)).Ping(ctx); err == nil {
		t.Error("expected error for non-directory path")
	}
}

func awaitReady(t *testing.T, addr string, deadline time.Duration) error {
	t.Helper()
	until := time.Now().Add(deadline)
	for {
		resp, err := http.Get("http://" + addr + "/readyz")
		if err == nil {
			status := resp.StatusCode
			body, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if status == http.StatusOK {
				return nil
			}
			if time.Now().After(until) {
				return errors.New("status=" + http.StatusText(status) + " body=" + strings.TrimSpace(string(body)))
			}
		} else if time.Now().After(until) {
			return err
		}
		time.Sleep(50 * time.Millisecond)
	}
}
