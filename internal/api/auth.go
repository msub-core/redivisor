package api

import (
	"context"
	"crypto/subtle"
	"net"
	"net/http"
	"strings"
)

// AuthConfig controls how the API is protected.
//
// When Token is set, every /api/v1 request must carry a matching
// "Authorization: Bearer <token>" header.
//
// When Token is empty, redivisor runs in a deliberately conservative
// "loopback-only" mode: requests are accepted only from 127.0.0.0/8 and
// ::1. This keeps a token-less dev setup usable without silently
// exposing an unauthenticated API to the network — binding to
// 0.0.0.0 without a token simply yields 403s for non-local clients.
//
// BootstrapCheck, if set, gates protected endpoints behind the
// first-run wizard: a request that passes auth still gets a 401 with
// code "setup_required" until BootstrapCheck reports the bootstrap is
// complete. Setup endpoints sit outside this middleware so the wizard
// itself stays reachable.
type AuthConfig struct {
	Token          string
	BootstrapCheck func(ctx context.Context) (completed bool, err error)
}

// AuthMiddleware enforces AuthConfig. It is intended to wrap the
// /api/v1 subtree only — liveness and readiness probes stay open so
// orchestrators can reach them without credentials.
func AuthMiddleware(cfg AuthConfig) func(http.Handler) http.Handler {
	tokenMode := cfg.Token != ""
	tokenBytes := []byte(cfg.Token)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if tokenMode {
				if !bearerMatches(r, tokenBytes) {
					WriteError(w, r, http.StatusUnauthorized, "unauthorized",
						"missing or invalid bearer token")
					return
				}
			} else if !isLoopback(r.RemoteAddr) {
				WriteError(w, r, http.StatusForbidden, "loopback_only",
					"API token is not configured; only loopback clients are allowed")
				return
			}

			// Bootstrap gate: even loopback / bearer-authed callers
			// can't use the API until the first-run wizard is done.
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
			next.ServeHTTP(w, r)
		})
	}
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
