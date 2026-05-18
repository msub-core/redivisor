package api

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/rs/zerolog"
)

// RouterConfig wires the router's collaborators. As new handlers land
// they get fields here so the router stays declarative.
type RouterConfig struct {
	Logger    zerolog.Logger
	Health    *HealthHandler
	Auth      AuthConfig
	AuthAPI   *AuthHandler
	Setup     *SetupHandler
	Instances *InstancesHandler
	Backups   *BackupsHandler
	Keys      *KeysHandler
	Stats     *StatsHandler
	Schedules *SchedulesHandler
	Retention *RetentionHandler
	// WebUI, if set, serves the embedded dashboard for every path not
	// claimed by the API. Leave nil in API-only deployments.
	WebUI http.Handler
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
	// without having to know about the API version — and crucially,
	// without credentials.
	r.Get("/healthz", cfg.Health.Live)
	r.Get("/readyz", cfg.Health.Ready)

	authMW := AuthMiddleware(cfg.Auth)

	r.Route("/api/v1", func(r chi.Router) {
		// Setup endpoints are reachable without a token (bootstrap
		// happens before any account or token exists). They sit
		// *outside* AuthMiddleware so a fresh install can complete
		// the wizard.
		if cfg.Setup != nil {
			r.Mount("/setup", cfg.Setup.Routes())
		}

		// Auth endpoints mix public (login) and protected (logout, me)
		// routes. The AuthHandler scopes its own subtree, passing the
		// shared middleware in so /logout and /me share the same gate
		// as everything else.
		if cfg.AuthAPI != nil {
			r.Mount("/auth", cfg.AuthAPI.Routes(authMW))
		}

		// Everything else under /api/v1 is gated by the auth
		// middleware (bearer token / session / loopback).
		r.Group(func(r chi.Router) {
			r.Use(authMW)

			r.Get("/version", VersionHandler)
			if cfg.Instances != nil {
				r.Mount("/instances", cfg.Instances.Routes())
			}
			if cfg.Backups != nil {
				// Creating a backup is scoped under its parent instance
				// so the path mirrors the resource hierarchy...
				r.Post("/instances/{id}/backups", cfg.Backups.CreateForInstance)
				// ...while listing and lookup live at the top level.
				r.Mount("/backups", cfg.Backups.Routes())
			}
			if cfg.Keys != nil {
				// Key browser is a sub-resource of an instance — both
				// list and lookup get mounted under /instances/{id}.
				cfg.Keys.Mount(r)
			}
			if cfg.Stats != nil {
				// commandstats + slowlog also mount under the parent
				// instance — they are observability reads, not their
				// own resource.
				cfg.Stats.Mount(r)
			}
			if cfg.Schedules != nil {
				// /instances/{id}/schedule — UPSERT semantics, one
				// schedule per instance, gets reloaded into the live
				// cron after every write.
				cfg.Schedules.Mount(r)
			}
			if cfg.Retention != nil {
				// /instances/{id}/retention — keep_daily / weekly /
				// monthly + /preview for the UI dry-run.
				cfg.Retention.Mount(r)
			}
		})

		// Unknown /api/v1 paths must keep the envelope shape so clients
		// don't accidentally render SPA HTML as data. We register a
		// catchall inside the sub-route so it wins over the top-level
		// /* SPA handler (chi resolves more specific routes first).
		r.HandleFunc("/*", notFoundHandler)
	})

	// The dashboard catches everything else — index.html with SPA
	// fallback, or a clear 503 if the bundle hasn't been built.
	if cfg.WebUI != nil {
		r.Handle("/*", cfg.WebUI)
	} else {
		r.NotFound(notFoundHandler)
		r.MethodNotAllowed(methodNotAllowedHandler)
	}

	return r
}

func notFoundHandler(w http.ResponseWriter, r *http.Request) {
	WriteError(w, r, http.StatusNotFound, "not_found", "no handler for "+r.URL.Path)
}

func methodNotAllowedHandler(w http.ResponseWriter, r *http.Request) {
	WriteError(w, r, http.StatusMethodNotAllowed, "method_not_allowed", "method "+r.Method+" is not allowed on "+r.URL.Path)
}
