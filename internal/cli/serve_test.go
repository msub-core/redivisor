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
	"path/filepath"
	"strings"
	"testing"
	"time"
)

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
