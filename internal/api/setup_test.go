package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/rs/zerolog"

	"github.com/lee101570/redivisor/internal/setup"
	"github.com/lee101570/redivisor/internal/store"
	"github.com/lee101570/redivisor/internal/users"
)

// setupRig builds a router with the setup handler + bootstrap gate
// wired up, and returns it together with the underlying setup service
// so tests can introspect/seed state directly.
type setupRig struct {
	router http.Handler
	svc    *setup.Service
}

func newSetupRig(t *testing.T) *setupRig {
	t.Helper()
	ctx := context.Background()

	dsn := filepath.Join(t.TempDir(), "metadata.db")
	s, err := store.Open(ctx, store.Config{Driver: store.DriverSQLite, DSN: dsn})
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if err := s.Up(ctx); err != nil {
		t.Fatalf("Up: %v", err)
	}

	usersRepo := users.NewRepository(s.DB())
	svc := setup.NewService(s.DB(), usersRepo)

	router := NewRouter(RouterConfig{
		Logger: zerolog.Nop(),
		Health: NewHealthHandler(),
		Setup:  NewSetupHandler(svc),
		Auth: AuthConfig{
			BootstrapCheck: func(ctx context.Context) (bool, error) {
				st, err := svc.Status(ctx)
				return st.Completed, err
			},
		},
	})
	return &setupRig{router: router, svc: svc}
}

func TestSetupStatusOnFreshInstall(t *testing.T) {
	t.Parallel()
	rig := newSetupRig(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/setup/status", nil)
	req.RemoteAddr = "127.0.0.1:55555"
	rec := httptest.NewRecorder()
	rig.router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", rec.Code, rec.Body)
	}
	var resp struct {
		Data setupStatusDTO `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Data.Completed {
		t.Errorf("fresh install should report completed=false")
	}
}

func TestProtectedEndpointReturnsSetupRequired(t *testing.T) {
	t.Parallel()
	rig := newSetupRig(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/version", nil)
	req.RemoteAddr = "127.0.0.1:55555"
	rec := httptest.NewRecorder()
	rig.router.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
	env := decodeEnvelope(t, rec.Body)
	if env.Error == nil || env.Error.Code != "setup_required" {
		t.Errorf("unexpected error: %+v", env.Error)
	}
}

func TestSetupCompleteHappyPath(t *testing.T) {
	t.Parallel()
	rig := newSetupRig(t)
	ctx := context.Background()

	// Issue a setup token directly (matches what serve does at startup).
	token, created, err := rig.svc.EnsureToken(ctx, "")
	if err != nil || !created {
		t.Fatalf("EnsureToken: created=%v err=%v", created, err)
	}

	payload := fmt.Sprintf(`{
		"token": %q,
		"username": "admin",
		"email": "admin@example.com",
		"display_name": "Admin",
		"password": "longenoughpassword",
		"locale": "ko",
		"timezone": "Asia/Seoul"
	}`, token)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/setup", bytes.NewBufferString(payload))
	req.RemoteAddr = "127.0.0.1:55555"
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	rig.router.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("complete status = %d, body=%s", rec.Code, rec.Body)
	}
	var resp struct {
		Data completeSetupResponse `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Data.UserID == "" {
		t.Fatal("expected user_id in response")
	}

	// After completion the protected version endpoint must work.
	req = httptest.NewRequest(http.MethodGet, "/api/v1/version", nil)
	req.RemoteAddr = "127.0.0.1:55555"
	rec = httptest.NewRecorder()
	rig.router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("post-bootstrap version status = %d, body=%s", rec.Code, rec.Body)
	}
}

func TestSetupRejectsWrongToken(t *testing.T) {
	t.Parallel()
	rig := newSetupRig(t)
	if _, _, err := rig.svc.EnsureToken(context.Background(), ""); err != nil {
		t.Fatalf("EnsureToken: %v", err)
	}

	payload := `{"token":"wrong","username":"admin","email":"a@b.co","display_name":"x","password":"longenoughpassword"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/setup", bytes.NewBufferString(payload))
	req.RemoteAddr = "127.0.0.1:55555"
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	rig.router.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401 (body=%s)", rec.Code, rec.Body)
	}
	env := decodeEnvelope(t, rec.Body)
	if env.Error == nil || env.Error.Code != "invalid_token" {
		t.Errorf("unexpected error: %+v", env.Error)
	}
}

func TestSetupRejectsSecondCompletion(t *testing.T) {
	t.Parallel()
	rig := newSetupRig(t)
	ctx := context.Background()
	token, _, _ := rig.svc.EnsureToken(ctx, "")

	// First completion.
	first := fmt.Sprintf(`{
		"token": %q, "username": "admin", "email": "admin@example.com", "display_name": "A",
		"password": "longenoughpassword"
	}`, token)
	rec := httptest.NewRecorder()
	rig.router.ServeHTTP(rec, postJSON("/api/v1/setup", first))
	if rec.Code != http.StatusCreated {
		t.Fatalf("first complete: %d", rec.Code)
	}

	// Second attempt → 409.
	rec = httptest.NewRecorder()
	rig.router.ServeHTTP(rec, postJSON("/api/v1/setup", first))
	if rec.Code != http.StatusConflict {
		t.Fatalf("second complete: status = %d, want 409", rec.Code)
	}
}

func TestSetupValidationErrors(t *testing.T) {
	t.Parallel()
	rig := newSetupRig(t)
	if _, _, err := rig.svc.EnsureToken(context.Background(), ""); err != nil {
		t.Fatalf("EnsureToken: %v", err)
	}

	// Non-loopback caller with no token → handler's own validation
	// path must reject it before the service ever runs. (Loopback
	// callers are exempt; see TestSetupLoopbackExempt.)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/setup",
		bytes.NewBufferString(`{"username":"admin","email":"a@b.co","display_name":"x","password":"longenoughpassword"}`))
	req.RemoteAddr = "203.0.113.10:55555"
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	rig.router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("missing-token status = %d, want 400", rec.Code)
	}
}

// TestSetupStatusReportsTokenRequired pins down the loopback-detection
// half of the contract: the wizard relies on the boolean to know
// whether to hide the token step.
func TestSetupStatusReportsTokenRequired(t *testing.T) {
	t.Parallel()
	rig := newSetupRig(t)

	cases := []struct {
		name       string
		remoteAddr string
		want       bool
	}{
		{"loopback IPv4", "127.0.0.1:55555", false},
		{"loopback IPv6", "[::1]:55555", false},
		{"external", "203.0.113.10:55555", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/v1/setup/status", nil)
			req.RemoteAddr = tc.remoteAddr
			rec := httptest.NewRecorder()
			rig.router.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, body=%s", rec.Code, rec.Body)
			}
			var resp struct {
				Data setupStatusDTO `json:"data"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if resp.Data.TokenRequired != tc.want {
				t.Errorf("TokenRequired = %v, want %v", resp.Data.TokenRequired, tc.want)
			}
		})
	}
}

// TestSetupLoopbackExempt covers the docker / homelab scenario: no
// REDIVISOR_SETUP_TOKEN was set, no token has been minted (or the
// operator simply didn't fish it out of the log), and the operator
// opens the wizard from localhost. The completion should go through
// without a token.
func TestSetupLoopbackExempt(t *testing.T) {
	t.Parallel()
	rig := newSetupRig(t)
	// Deliberately *not* calling EnsureToken — there is no stored
	// token at all, which is the worst case for the loopback path.

	payload := `{
		"username": "admin",
		"email": "admin@example.com",
		"display_name": "Admin",
		"password": "longenoughpassword"
	}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/setup",
		bytes.NewBufferString(payload))
	req.RemoteAddr = "127.0.0.1:55555"
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	rig.router.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("loopback complete status = %d, body=%s", rec.Code, rec.Body)
	}
	st, err := rig.svc.Status(context.Background())
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if !st.Completed {
		t.Fatal("expected bootstrap to be marked complete")
	}
}

func postJSON(target, body string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, target, bytes.NewBufferString(body))
	req.RemoteAddr = "127.0.0.1:55555"
	req.Header.Set("Content-Type", "application/json")
	return req
}
