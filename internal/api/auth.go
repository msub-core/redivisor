package api

import (
	"context"
	"crypto/subtle"
	"net"
	"net/http"
	"strings"

	"github.com/lee101570/redivisor/internal/users"
)

// SessionCookieName is the cookie the dashboard sets after a
// successful login. Centralised so the handler + middleware stay in
// sync.
const SessionCookieName = "redivisor_session"

// AuthConfig controls how the API is protected.
//
// Redivisor supports three auth modes and resolves them strictly:
//
//   - **Token mode** — Token is non-empty. Every /api/v1 request must
//     carry a matching "Authorization: Bearer <token>" header. This is
//     the production deployment shape. Sessions and loopback are NOT
//     accepted in this mode so a misconfigured proxy can't downgrade
//     auth.
//
//   - **Session / loopback mode** — Token is empty. The API accepts
//     either:
//     (a) a valid session cookie (when SessionLookup is configured), or
//     (b) a request from a loopback address (development convenience).
//
// BootstrapCheck, if set, gates every protected endpoint behind the
// first-run wizard. /api/v1/setup/* sits outside this middleware so the
// wizard itself stays reachable.
type AuthConfig struct {
	Token          string
	SessionLookup  func(ctx context.Context, token string) (*users.User, error)
	BootstrapCheck func(ctx context.Context) (completed bool, err error)
}

// CurrentUser returns the user attached to ctx by the auth middleware,
// or nil when the request authenticated via a non-user-aware path
// (bearer token, loopback).
func CurrentUser(ctx context.Context) *users.User {
	if u, ok := ctx.Value(currentUserKey).(*users.User); ok {
		return u
	}
	return nil
}

type ctxKey int

const currentUserKey ctxKey = iota + 1

// withCurrentUser attaches u to ctx so downstream handlers can pull it
// via CurrentUser. Kept package-private so only the middleware and
// auth handlers can set it.
func withCurrentUser(ctx context.Context, u *users.User) context.Context {
	return context.WithValue(ctx, currentUserKey, u)
}

// AuthMiddleware enforces AuthConfig. It is intended to wrap the
// /api/v1 subtree only — liveness and readiness probes stay open so
// orchestrators can reach them without credentials.
func AuthMiddleware(cfg AuthConfig) func(http.Handler) http.Handler {
	tokenMode := cfg.Token != ""
	tokenBytes := []byte(cfg.Token)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var (
				authedUser *users.User
				authedOK   bool
			)

			if tokenMode {
				if !bearerMatches(r, tokenBytes) {
					WriteError(w, r, http.StatusUnauthorized, "unauthorized",
						"missing or invalid bearer token")
					return
				}
				authedOK = true
			} else {
				// Session/loopback mode: try a session cookie first; fall
				// back to loopback. Either alone is enough.
				if u, ok := authenticateSession(r, cfg.SessionLookup); ok {
					authedUser = u
					authedOK = true
				} else if isLoopback(r.RemoteAddr) {
					authedOK = true
				}
				if !authedOK {
					WriteError(w, r, http.StatusUnauthorized, "unauthorized",
						"login required")
					return
				}
			}

			// Bootstrap gate: even authenticated callers can't use the
			// API until the first-run wizard is done.
			if cfg.BootstrapCheck != nil {
				done, err := cfg.BootstrapCheck(r.Context())
				if err != nil {
					WriteError(w, r, http.StatusInternalServerError,
						"bootstrap_check_failed", err.Error())
					return
				}
				if !done {
					WriteError(w, r, http.StatusUnauthorized, "setup_required",
						"complete the initial setup at /api/v1/setup first")
					return
				}
			}

			if authedUser != nil {
				r = r.WithContext(withCurrentUser(r.Context(), authedUser))
			}
			next.ServeHTTP(w, r)
		})
	}
}

// authenticateSession looks up the session cookie, if any, and resolves
// it to a user via lookup. Returns (nil, false) when there's no cookie,
// no lookup configured, or the cookie is invalid/expired — callers
// should fall back to whatever the next mode allows.
func authenticateSession(
	r *http.Request,
	lookup func(ctx context.Context, token string) (*users.User, error),
) (*users.User, bool) {
	if lookup == nil {
		return nil, false
	}
	cookie, err := r.Cookie(SessionCookieName)
	if err != nil || cookie.Value == "" {
		return nil, false
	}
	user, err := lookup(r.Context(), cookie.Value)
	if err != nil || user == nil {
		return nil, false
	}
	// Be defensive: deactivated accounts must not authenticate even if
	// a valid session row exists.
	if !user.IsActive {
		return nil, false
	}
	return user, true
}

// bearerMatches reports whether the request carries the expected bearer
// token. The comparison is constant-time to avoid leaking the token
// length or contents through timing.
func bearerMatches(r *http.Request, want []byte) bool {
	const prefix = "Bearer "
	h := r.Header.Get("Authorization")
	if !strings.HasPrefix(h, prefix) {
		return false
	}
	got := []byte(strings.TrimSpace(h[len(prefix):]))
	return subtle.ConstantTimeCompare(got, want) == 1
}

// isLoopback reports whether remoteAddr (host:port, as found on
// http.Request.RemoteAddr) is a loopback address.
func isLoopback(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		// Some transports (e.g. unix sockets in tests) leave RemoteAddr
		// without a port. Treat a bare, parseable IP the same way.
		host = remoteAddr
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	return ip.IsLoopback()
}
