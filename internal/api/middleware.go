package api

import (
	"net/http"
	"runtime/debug"
	"time"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/rs/zerolog"

	"github.com/lee101570/redivisor/internal/obs"
)

// LoggerMiddleware injects a per-request zerolog.Logger into the
// request context, then logs one summary line after the handler
// returns. The summary always carries request_id, method, route,
// status, bytes, and duration so a single log line is enough to
// reconstruct what happened.
func LoggerMiddleware(base zerolog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)

			reqID := middleware.GetReqID(r.Context())
			l := base.With().
				Str("request_id", reqID).
				Str("method", r.Method).
				Str("path", r.URL.Path).
				Str("remote_addr", r.RemoteAddr).
				Logger()
			ctx := obs.IntoContext(r.Context(), l)

			next.ServeHTTP(ww, r.WithContext(ctx))

			ev := l.Info()
			if ww.Status() >= 500 {
				ev = l.Error()
			} else if ww.Status() >= 400 {
				ev = l.Warn()
			}
			ev.
				Int("status", ww.Status()).
				Int("bytes", ww.BytesWritten()).
				Dur("duration", time.Since(start)).
				Msg("http_request")
		})
	}
}

// RecoverMiddleware turns panics into 500 responses while logging the
// stack trace. It must be installed AFTER LoggerMiddleware so the
// context carries the per-request logger.
func RecoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			rec := recover()
			if rec == nil {
				return
			}
			if rec == http.ErrAbortHandler { //nolint:errorlint // sentinel by identity
				panic(rec)
			}
			l := obs.FromContext(r.Context())
			l.Error().
				Interface("panic", rec).
				Str("stack", string(debug.Stack())).
				Msg("handler panic")

			WriteError(w, r, http.StatusInternalServerError, "internal_error", "internal server error")
		}()
		next.ServeHTTP(w, r)
	})
}
