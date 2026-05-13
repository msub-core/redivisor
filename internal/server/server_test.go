package server

import (
	"context"
	"io"
	"net"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rs/zerolog"
)

// pickFreePort asks the kernel for an ephemeral port we can bind.
// Using ":0" directly on http.Server makes the actual port hard to
// retrieve later; binding ourselves first is more reliable.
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

func TestServerStartsAndShutsDown(t *testing.T) {
	t.Parallel()

	var hits atomic.Int32
	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("hi"))
	})

	addr := pickFreePort(t)
	var ready atomic.Bool
	s := New(Config{
		Addr:    addr,
		Handler: handler,
		Logger:  zerolog.Nop(),
		ReadyHook: func() {
			ready.Store(true)
		},
		ShutdownTimeout: 2 * time.Second,
	})

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()

	// Wait for the listener to come up. ReadyHook fires before
	// ListenAndServe blocks, so this poll converges fast.
	dialDeadline := time.Now().Add(2 * time.Second)
	for {
		if !ready.Load() {
			if time.Now().After(dialDeadline) {
				t.Fatal("server never reported ready")
			}
			time.Sleep(10 * time.Millisecond)
			continue
		}
		conn, err := net.DialTimeout("tcp", addr, 200*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			break
		}
		if time.Now().After(dialDeadline) {
			t.Fatalf("never able to dial: %v", err)
		}
		time.Sleep(10 * time.Millisecond)
	}

	resp, err := http.Get("http://" + addr + "/")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || string(body) != "hi" {
		t.Errorf("unexpected response: %d %q", resp.StatusCode, body)
	}
	if hits.Load() != 1 {
		t.Errorf("hits = %d, want 1", hits.Load())
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Run returned %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Run did not return after cancel")
	}
}

func TestServerSurfacesListenError(t *testing.T) {
	t.Parallel()

	// Bind the port first so Server can't.
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer l.Close()

	s := New(Config{
		Addr:    l.Addr().String(),
		Handler: http.NotFoundHandler(),
		Logger:  zerolog.Nop(),
	})

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if err := s.Run(ctx); err == nil {
		t.Fatal("expected listen error, got nil")
	}
}
