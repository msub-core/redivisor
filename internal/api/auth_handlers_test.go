package api

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"github.com/lee101570/redivisor/internal/store"
	"github.com/lee101570/redivisor/internal/users"
)

// authRig wires AuthHandler against a real users + sessions store and
// returns the router + handler + a seeded admin user so tests can
// drive login/logout end to end.
type authRig struct {
	router   http.Handler
	authAPI  *AuthHandler
	db       *sql.DB
	users    *users.Repository
	sessions *users.SessionRepository
	adminID  string
}

func (r *authRig) execSQL(ctx context.Context, q string, args ...any) (sql.Result, error) {
	return r.db.ExecContext(ctx, q, args...)
}

func newAuthRig(t *testing.T) *authRig {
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
	sessionsRepo := users.NewSessionRepository(s.DB())
	authAPI := NewAuthHandler(usersRepo, sessionsRepo)

	adminID, err := usersRepo.Create(ctx, users.NewUserInput{
		Username:    "admin",
		Email:       "admin@example.com",
		DisplayName: "Admin",
		Password:    "longenoughpassword",
		Role:        users.RoleAdmin,
	})
	if err != nil {
		t.Fatalf("seed admin: %v", err)
	}

	router := NewRouter(RouterConfig{
		Logger:  zerolog.Nop(),
		Health:  NewHealthHandler(),
		AuthAPI: authAPI,
		Auth: AuthConfig{
			// No bearer token → session/loopback mode.
			SessionLookup: authAPI.LookupSession,
		},
	})

	return &authRig{
		router:   router,
		authAPI:  authAPI,
		db:       s.DB(),
		users:    usersRepo,
		sessions: sessionsRepo,
		adminID:  adminID,
	}
}

func loginRequestFor(identifier, password string) *http.Request {
	body := bytes.NewBufferString(`{"identifier":"` + identifier + `","password":"` + password + `"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", body)
	// Non-loopback so we know it's the session, not the loopback rule,
	// that lets us in.
	req.RemoteAddr = "203.0.113.7:55555"
	req.Header.Set("Content-Type", "application/json")
	return req
}

func cookieFor(rec *httptest.ResponseRecorder) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == SessionCookieName {
			return c
		}
	}
	return nil
}

func TestLoginHappyPathIssuesCookie(t *testing.T) {
	t.Parallel()
	rig := newAuthRig(t)

	rec := httptest.NewRecorder()
	rig.router.ServeHTTP(rec, loginRequestFor("admin@example.com", "longenoughpassword"))

	if rec.Code != http.StatusOK {
		t.Fatalf("login status = %d, body=%s", rec.Code, rec.Body)
	}
	cookie := cookieFor(rec)
	if cookie == nil || cookie.Value == "" {
		t.Fatalf("expected session cookie, got %v", rec.Result().Cookies())
	}
	if !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode {
		t.Errorf("cookie security attrs not set: %+v", cookie)
	}

	var resp struct {
		Data userDTO `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Data.Username != "admin" || resp.Data.Email != "admin@example.com" || resp.Data.Role != "admin" {
		t.Errorf("unexpected user DTO: %+v", resp.Data)
	}
	if resp.Data.LastLoginAt == nil {
		t.Errorf("LastLoginAt should be set after login")
	}
}

func TestLoginRejectsWrongPassword(t *testing.T) {
	t.Parallel()
	rig := newAuthRig(t)
	rec := httptest.NewRecorder()
	rig.router.ServeHTTP(rec, loginRequestFor("admin@example.com", "wrongpassword"))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
	env := decodeEnvelope(t, rec.Body)
	if env.Error == nil || env.Error.Code != "bad_credentials" {
		t.Errorf("unexpected error: %+v", env.Error)
	}
}

func TestLoginRejectsUnknownEmailWithoutLeakingExistence(t *testing.T) {
	t.Parallel()
	rig := newAuthRig(t)
	rec := httptest.NewRecorder()
	rig.router.ServeHTTP(rec, loginRequestFor("ghost@example.com", "longenoughpassword"))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
	env := decodeEnvelope(t, rec.Body)
	// Same code as wrong password — different codes would leak account
	// existence.
	if env.Error == nil || env.Error.Code != "bad_credentials" {
		t.Errorf("unexpected error: %+v", env.Error)
	}
}

func TestProtectedEndpointRequiresLogin(t *testing.T) {
	t.Parallel()
	rig := newAuthRig(t)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	req.RemoteAddr = "203.0.113.7:55555" // non-loopback
	rec := httptest.NewRecorder()
	rig.router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("/me without session status = %d, want 401", rec.Code)
	}
}

func TestMeReturnsCurrentUser(t *testing.T) {
	t.Parallel()
	rig := newAuthRig(t)

	rec := httptest.NewRecorder()
	rig.router.ServeHTTP(rec, loginRequestFor("admin@example.com", "longenoughpassword"))
	cookie := cookieFor(rec)
	if cookie == nil {
		t.Fatalf("login did not produce a cookie: %s", rec.Body)
	}

	meReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	meReq.RemoteAddr = "203.0.113.7:55555"
	meReq.AddCookie(cookie)
	rec = httptest.NewRecorder()
	rig.router.ServeHTTP(rec, meReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("/me status = %d, body=%s", rec.Code, rec.Body)
	}
	var resp struct {
		Data userDTO `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Data.ID != rig.adminID {
		t.Errorf("/me user_id = %q, want %q", resp.Data.ID, rig.adminID)
	}
}

func TestLogoutRevokesSession(t *testing.T) {
	t.Parallel()
	rig := newAuthRig(t)

	// login
	rec := httptest.NewRecorder()
	rig.router.ServeHTTP(rec, loginRequestFor("admin@example.com", "longenoughpassword"))
	cookie := cookieFor(rec)

	// logout
	logoutReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	logoutReq.RemoteAddr = "203.0.113.7:55555"
	logoutReq.AddCookie(cookie)
	rec = httptest.NewRecorder()
	rig.router.ServeHTTP(rec, logoutReq)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("logout status = %d", rec.Code)
	}

	// /me must now be unauthorized.
	meReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	meReq.RemoteAddr = "203.0.113.7:55555"
	meReq.AddCookie(cookie)
	rec = httptest.NewRecorder()
	rig.router.ServeHTTP(rec, meReq)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("/me after logout status = %d, want 401", rec.Code)
	}
}

func TestInactiveUserCannotLogIn(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	rig := newAuthRig(t)

	if _, err := rig.execSQL(ctx, `UPDATE users SET is_active = 0 WHERE id = ?`, rig.adminID); err != nil {
		t.Fatalf("deactivate: %v", err)
	}

	rec := httptest.NewRecorder()
	rig.router.ServeHTTP(rec, loginRequestFor("admin@example.com", "longenoughpassword"))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("inactive login status = %d, want 401", rec.Code)
	}
}

func TestTokenModeIgnoresSessionCookie(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	dsn := filepath.Join(t.TempDir(), "metadata.db")
	s, err := store.Open(ctx, store.Config{Driver: store.DriverSQLite, DSN: dsn})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if err := s.Up(ctx); err != nil {
		t.Fatalf("Up: %v", err)
	}

	usersRepo := users.NewRepository(s.DB())
	sessionsRepo := users.NewSessionRepository(s.DB())
	authAPI := NewAuthHandler(usersRepo, sessionsRepo)
	uid, err := usersRepo.Create(ctx, users.NewUserInput{
		Username: "admin", Email: "admin@example.com", DisplayName: "A",
		Password: "longenoughpassword", Role: users.RoleAdmin,
	})
	if err != nil {
		t.Fatalf("seed: %v", err)
	}

	// Mint a real, valid session for that user — exactly what /login
	// would have produced if it were reachable.
	issued, err := sessionsRepo.Issue(ctx, uid, time.Hour, "", "")
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}

	// Token mode: the valid session cookie MUST NOT authenticate the
	// request — only the bearer token does.
	router := NewRouter(RouterConfig{
		Logger:  zerolog.Nop(),
		Health:  NewHealthHandler(),
		AuthAPI: authAPI,
		Auth: AuthConfig{
			Token:         "secret-token",
			SessionLookup: authAPI.LookupSession,
		},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/version", nil)
	req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: issued.Token})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("session-only request in token mode status = %d, want 401", rec.Code)
	}

	// With the bearer token it should succeed.
	req = httptest.NewRequest(http.MethodGet, "/api/v1/version", nil)
	req.Header.Set("Authorization", "Bearer secret-token")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("bearer-only status = %d, want 200 (body=%s)", rec.Code, rec.Body)
	}
}

func TestLoginRequiresFields(t *testing.T) {
	t.Parallel()
	rig := newAuthRig(t)
	rec := httptest.NewRecorder()
	rig.router.ServeHTTP(rec, postJSON("/api/v1/auth/login", `{}`))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

// Sanity check the no-port RemoteAddr branch in clientIP.
func TestClientIPNoPort(t *testing.T) {
	t.Parallel()
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "127.0.0.1"
	if got := clientIP(r); !strings.HasPrefix(got, "127.0.0.1") {
		t.Errorf("clientIP no-port = %q", got)
	}
}
