package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rs/zerolog"
)

// routerForAuth builds a minimal router with just the health handler so
// auth behaviour can be exercised against /api/v1/version.
func routerForAuth(auth AuthConfig) http.Handler {
	return NewRouter(RouterConfig{
		Logger: zerolog.Nop(),
		Health: NewHealthHandler(),
		Auth:   auth,
	})
}

func TestAuthLoopbackOnlyMode(t *testing.T) {
	t.Parallel()
	r := routerForAuth(AuthConfig{}) // no token → loopback-only

	t.Run("loopback allowed", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/version", nil)
		req.RemoteAddr = "127.0.0.1:40000"
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("loopback status = %d, want 200", rec.Code)
		}
	})

	t.Run("ipv6 loopback allowed", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/version", nil)
		req.RemoteAddr = "[::1]:40000"
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("ipv6 loopback status = %d, want 200", rec.Code)
		}
	})

	t.Run("non-loopback without session is unauthorized", func(t *testing.T) {
		// In session/loopback mode (no token), a non-loopback request
		// without a session cookie is "login required" — a 401, not
		// a flat 403 — so the dashboard knows to surface the login
		// screen instead of a hard wall.
		req := httptest.NewRequest(http.MethodGet, "/api/v1/version", nil)
		req.RemoteAddr = "203.0.113.7:40000"
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("non-loopback status = %d, want 401", rec.Code)
		}
		env := decodeEnvelope(t, rec.Body)
		if env.Error == nil || env.Error.Code != "unauthorized" {
			t.Errorf("unexpected error: %+v", env.Error)
		}
	})
}

func TestAuthTokenMode(t *testing.T) {
	t.Parallel()
	r := routerForAuth(AuthConfig{Token: "s3cret-token"})

	// In token mode, even non-loopback clients are allowed WITH a token.
	t.Run("valid token from any address", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/version", nil)
		req.RemoteAddr = "203.0.113.7:40000"
		req.Header.Set("Authorization", "Bearer s3cret-token")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("valid token status = %d, want 200", rec.Code)
		}
	})

	t.Run("missing token", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/version", nil)
		req.RemoteAddr = "127.0.0.1:40000" // loopback doesn't help in token mode
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("missing token status = %d, want 401", rec.Code)
		}
	})

	t.Run("wrong token", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/version", nil)
		req.Header.Set("Authorization", "Bearer wrong")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("wrong token status = %d, want 401", rec.Code)
		}
	})

	t.Run("malformed header", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/version", nil)
		req.Header.Set("Authorization", "Token s3cret-token") // not "Bearer "
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("malformed header status = %d, want 401", rec.Code)
		}
	})
}

func TestAuthDoesNotGuardHealthProbes(t *testing.T) {
	t.Parallel()
	// Even in token mode, /healthz and /readyz must answer without creds
	// so orchestrators can probe the process.
	r := routerForAuth(AuthConfig{Token: "s3cret-token"})

	for _, path := range []string{"/healthz", "/readyz"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.RemoteAddr = "203.0.113.7:40000" // non-loopback, no token
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		// /healthz → 200, /readyz → 503 (not ready) — but crucially
		// neither is 401/403.
		if rec.Code == http.StatusUnauthorized || rec.Code == http.StatusForbidden {
			t.Errorf("%s should not be auth-guarded, got %d", path, rec.Code)
		}
	}
}

func TestIsLoopback(t *testing.T) {
	t.Parallel()
	cases := map[string]bool{
		"127.0.0.1:8080": true,
		"127.0.0.1":      true,
		"[::1]:8080":     true,
		"::1":            true,
		"10.0.0.1:8080":  false,
		"203.0.113.7":    false,
		"garbage":        false,
		"":               false,
	}
	for in, want := range cases {
		if got := isLoopback(in); got != want {
			t.Errorf("isLoopback(%q) = %v, want %v", in, got, want)
		}
	}
}
