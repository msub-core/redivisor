package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rs/zerolog"
)

type fakePinger struct{ err error }

func (f fakePinger) Ping(_ context.Context) error { return f.err }

func newTestRouter(checkers ...namedChecker) *HealthHandler {
	h := NewHealthHandler()
	for _, c := range checkers {
		h.AddChecker(c.name, c.p)
	}
	return h
}

func decodeEnvelope(t *testing.T, body io.Reader) Envelope {
	t.Helper()
	var env Envelope
	if err := json.NewDecoder(body).Decode(&env); err != nil {
		t.Fatalf("decode envelope: %v", err)
	}
	return env
}

func TestHealthzAlwaysOK(t *testing.T) {
	t.Parallel()
	h := newTestRouter()
	r := NewRouter(RouterConfig{Logger: zerolog.Nop(), Health: h})

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	env := decodeEnvelope(t, rec.Body)
	if env.Error != nil {
		t.Errorf("unexpected error: %+v", env.Error)
	}
}

func TestReadyzNotReadyUntilFlagged(t *testing.T) {
	t.Parallel()
	h := newTestRouter()
	r := NewRouter(RouterConfig{Logger: zerolog.Nop(), Health: h})

	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}

	h.SetReady(true)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
}

func TestReadyzReportsCheckerFailure(t *testing.T) {
	t.Parallel()

	h := newTestRouter(namedChecker{name: "metadata", p: fakePinger{err: errors.New("boom")}})
	h.SetReady(true)
	r := NewRouter(RouterConfig{Logger: zerolog.Nop(), Health: h})

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
	env := decodeEnvelope(t, rec.Body)
	body, ok := env.Data.(map[string]any)
	if !ok {
		t.Fatalf("expected map in Data, got %T", env.Data)
	}
	if !strings.HasPrefix(body["metadata"].(string), "error:") {
		t.Errorf("expected error for metadata, got %v", body["metadata"])
	}
}

func TestVersionHandler(t *testing.T) {
	t.Parallel()

	h := newTestRouter()
	r := NewRouter(RouterConfig{Logger: zerolog.Nop(), Health: h})

	// /api/v1/version sits behind the auth middleware. With no token
	// configured, loopback clients are allowed — set RemoteAddr so the
	// httptest default (192.0.2.1) doesn't trip the loopback guard.
	req := httptest.NewRequest(http.MethodGet, "/api/v1/version", nil)
	req.RemoteAddr = "127.0.0.1:5555"
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	env := decodeEnvelope(t, rec.Body)
	data, ok := env.Data.(map[string]any)
	if !ok {
		t.Fatalf("expected map in Data, got %T", env.Data)
	}
	for _, key := range []string{"version", "commit", "go_version", "os", "arch"} {
		if _, ok := data[key]; !ok {
			t.Errorf("missing key %q in version payload: %+v", key, data)
		}
	}
}

func TestNotFoundUsesEnvelope(t *testing.T) {
	t.Parallel()
	h := newTestRouter()
	r := NewRouter(RouterConfig{Logger: zerolog.Nop(), Health: h})

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/no/such/path", nil))

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	env := decodeEnvelope(t, rec.Body)
	if env.Error == nil || env.Error.Code != "not_found" {
		t.Errorf("unexpected error envelope: %+v", env.Error)
	}
}

func TestRecoverMiddlewareCatchesPanic(t *testing.T) {
	t.Parallel()
	h := newTestRouter()
	r := NewRouter(RouterConfig{Logger: zerolog.Nop(), Health: h})
	r.Get("/boom", func(_ http.ResponseWriter, _ *http.Request) {
		panic("oh no")
	})

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/boom", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	env := decodeEnvelope(t, rec.Body)
	if env.Error == nil || env.Error.Code != "internal_error" {
		t.Errorf("expected internal_error envelope, got %+v", env.Error)
	}
}

func TestEnvelopeIncludesRequestID(t *testing.T) {
	t.Parallel()
	h := newTestRouter()
	r := NewRouter(RouterConfig{Logger: zerolog.Nop(), Health: h})

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req.Header.Set("X-Request-Id", "test-request-id")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	env := decodeEnvelope(t, rec.Body)
	if env.Meta.RequestID != "test-request-id" {
		t.Errorf("RequestID = %q, want %q", env.Meta.RequestID, "test-request-id")
	}
}
