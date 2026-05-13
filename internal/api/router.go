package api

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/rs/zerolog"
)

// RouterConfig wires the router's collaborators. As new handlers land
// (instances, backups, auth) they get fields here so the router stays
// declarative.
type RouterConfig struct {
	Logger zerolog.Logger
	Health *HealthHandler
}

// NewRouter returns the redivisor HTTP router.
func NewRouter(cfg RouterConfig) *chi.Mux {
	r := chi.NewRouter()

	// Order matters: RequestID first so every other middleware (and
	// every handler) gets a stable identifier.
	r.Use(middleware.RequestID)
	r.Use(LoggerMiddleware(cfg.Logger))
	r.Use(RecoverMiddleware)

	// Liveness/readiness sit outside /api/v1 so operators can probe
	// without having to know about the API version.
	r.Get("/healthz", cfg.Health.Live)
	r.Get("/readyz", cfg.Health.Ready)

	r.Route("/api/v1", func(r chi.Router) {
		r.Get("/version", VersionHandler)
	})

	// Default 404 / 405 also flow through our envelope shape.
	r.NotFound(notFoundHandler)
	r.MethodNotAllowed(methodNotAllowedHandler)

	return r
}

func notFoundHandler(w http.ResponseWriter, r *http.Request) {
	WriteError(w, r, http.StatusNotFound, "not_found", "no handler for "+r.URL.Path)
}

func methodNotAllowedHandler(w http.ResponseWriter, r *http.Request) {
	WriteError(w, r, http.StatusMethodNotAllowed, "method_not_allowed", "method "+r.Method+" is not allowed on "+r.URL.Path)
}
