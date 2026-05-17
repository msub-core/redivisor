package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/lee101570/redivisor/internal/users"
)

// DefaultSessionLifetime is the validity window of a freshly issued
// dashboard session. Long enough that operators don't get bounced out
// during a normal workday; short enough that an unattended laptop is
// not a permanent foothold.
const DefaultSessionLifetime = 7 * 24 * time.Hour

// AuthHandler implements the login/logout/me endpoints.
type AuthHandler struct {
	users    *users.Repository
	sessions *users.SessionRepository

	lifetime     time.Duration
	cookieSecure bool
}

// AuthHandlerOption tunes the handler.
type AuthHandlerOption func(*AuthHandler)

// WithSessionLifetime overrides the default 7-day lifetime.
func WithSessionLifetime(d time.Duration) AuthHandlerOption {
	return func(h *AuthHandler) { h.lifetime = d }
}

// WithSecureCookies forces Secure on the session cookie regardless of
// whether the request arrived over TLS. Useful behind a TLS-terminating
// proxy that strips r.TLS.
func WithSecureCookies(secure bool) AuthHandlerOption {
	return func(h *AuthHandler) { h.cookieSecure = secure }
}

// NewAuthHandler constructs the handler.
func NewAuthHandler(usersRepo *users.Repository, sessions *users.SessionRepository, opts ...AuthHandlerOption) *AuthHandler {
	h := &AuthHandler{
		users:    usersRepo,
		sessions: sessions,
		lifetime: DefaultSessionLifetime,
	}
	for _, opt := range opts {
		opt(h)
	}
	return h
}

// LookupSession is the AuthMiddleware-compatible adapter. The middleware
// calls it on every request that arrived with a session cookie.
func (h *AuthHandler) LookupSession(ctx context.Context, token string) (*users.User, error) {
	sess, err := h.sessions.Lookup(ctx, token)
	if err != nil {
		if errors.Is(err, users.ErrNotFound) {
			return nil, nil // not an error — middleware falls through to next mode
		}
		return nil, err
	}
	return h.users.ByID(ctx, sess.UserID)
}

// Routes returns the /auth subtree. Login is *not* gated by
// AuthMiddleware (the caller doesn't have a session yet); logout and
// /me are.
func (h *AuthHandler) Routes(mw func(http.Handler) http.Handler) chi.Router {
	r := chi.NewRouter()
	// Public.
	r.Post("/login", h.login)
	// Protected.
	r.Group(func(r chi.Router) {
		r.Use(mw)
		r.Post("/logout", h.logout)
		r.Get("/me", h.me)
	})
	return r
}

// --- handlers ---------------------------------------------------------

// loginRequest accepts either a username or an email under the same
// `identifier` key. The legacy `email` key is still honored so older
// clients (and curl recipes in the docs) continue to work.
type loginRequest struct {
	Identifier string `json:"identifier"`
	Email      string `json:"email"`
	Password   string `json:"password"`
}

type userDTO struct {
	ID          string     `json:"id"`
	Username    string     `json:"username"`
	Email       string     `json:"email,omitempty"`
	DisplayName string     `json:"display_name"`
	Role        string     `json:"role"`
	Locale      string     `json:"locale,omitempty"`
	Timezone    string     `json:"timezone,omitempty"`
	LastLoginAt *time.Time `json:"last_login_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}

func toUserDTO(u *users.User) userDTO {
	return userDTO{
		ID:          u.ID,
		Username:    u.Username,
		Email:       u.Email,
		DisplayName: u.DisplayName,
		Role:        string(u.Role),
		Locale:      u.Locale,
		Timezone:    u.Timezone,
		LastLoginAt: u.LastLoginAt,
		CreatedAt:   u.CreatedAt.UTC(),
	}
}

func (h *AuthHandler) login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := DecodeJSON(r, &req); err != nil {
		writeDecodeError(w, r, err)
		return
	}
	identifier := strings.TrimSpace(req.Identifier)
	if identifier == "" {
		identifier = strings.TrimSpace(req.Email)
	}
	if identifier == "" || req.Password == "" {
		WriteValidationError(w, r, "missing credentials", map[string]string{
			"identifier": "is required",
			"password":   "is required",
		})
		return
	}

	user, err := h.users.ByIdentifier(r.Context(), identifier)
	if err != nil {
		// Run the bcrypt comparison anyway so a "no such account" answer
		// doesn't return faster than "wrong password" and leak the
		// existence of an account.
		if errors.Is(err, users.ErrNotFound) {
			users.VerifyPassword(
				"$2a$12$abcdefghijklmnopqrstuuQqd5o2nFFJ4Q4n5DZN3yEZyJgUNbE2.S",
				req.Password,
			)
			writeBadCredentials(w, r)
			return
		}
		WriteError(w, r, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	if !user.IsActive {
		writeBadCredentials(w, r)
		return
	}
	if !users.VerifyPassword(user.PasswordHash, req.Password) {
		writeBadCredentials(w, r)
		return
	}

	issued, err := h.sessions.Issue(
		r.Context(), user.ID, h.lifetime,
		clientIP(r), r.UserAgent(),
	)
	if err != nil {
		WriteError(w, r, http.StatusInternalServerError, "session_issue_failed", err.Error())
		return
	}

	// Best-effort touch of last_login_at; failure here doesn't break
	// the login response.
	_ = h.users.TouchLastLogin(r.Context(), user.ID)

	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    issued.Token,
		Path:     "/",
		HttpOnly: true,
		Secure:   h.cookieSecure || r.TLS != nil,
		SameSite: http.SameSiteStrictMode,
		Expires:  issued.ExpiresAt,
	})

	// Re-fetch the user so the response shows the freshly bumped
	// last_login_at.
	user, _ = h.users.ByID(r.Context(), user.ID)
	WriteJSON(w, r, http.StatusOK, toUserDTO(user))
}

func (h *AuthHandler) logout(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(SessionCookieName)
	if err == nil && cookie.Value != "" {
		_ = h.sessions.Revoke(r.Context(), cookie.Value)
	}

	// Always clear the cookie, even when the caller had none.
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   h.cookieSecure || r.TLS != nil,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   -1,
	})
	w.WriteHeader(http.StatusNoContent)
}

func (h *AuthHandler) me(w http.ResponseWriter, r *http.Request) {
	u := CurrentUser(r.Context())
	if u == nil {
		// The middleware lets bearer-token and loopback callers
		// through without attaching a user. From the dashboard's
		// perspective that's still "not logged in" — answer 401 so
		// the SPA can route to the login screen instead of treating
		// a 404 as a server error.
		WriteError(w, r, http.StatusUnauthorized, "no_session",
			"this request is not associated with a logged-in user")
		return
	}
	WriteJSON(w, r, http.StatusOK, toUserDTO(u))
}

func writeBadCredentials(w http.ResponseWriter, r *http.Request) {
	WriteError(w, r, http.StatusUnauthorized, "bad_credentials",
		"username/email or password is incorrect")
}

// clientIP returns the request's remote IP without the port. Falls
// back to RemoteAddr verbatim if parsing fails — the value is purely
// for audit metadata, not for security decisions.
func clientIP(r *http.Request) string {
	addr := r.RemoteAddr
	if i := strings.LastIndexByte(addr, ':'); i >= 0 {
		// Beware of IPv6: prefer net.SplitHostPort if more sophistication
		// is needed; the LastIndexByte hack handles "host:port" and
		// "[::1]:port" alike for the purposes of the session log.
		return addr[:i]
	}
	return addr
}
