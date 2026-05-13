// Package server hosts the long-running HTTP server lifecycle —
// listener, graceful shutdown, and the wiring between the chi router
// and the underlying http.Server.
//
// Routing and handlers live in internal/api; this package owns the
// "how to run them" concerns so future entry points (a TUI-only mode,
// integration tests) can reuse the same building blocks.
package server

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/rs/zerolog"
)

// Config carries everything the server needs to bind a listener.
type Config struct {
	// Addr is the listen address (e.g. ":8080" or "127.0.0.1:8080").
	Addr string
	// Handler is the root http.Handler — usually the chi router from
	// internal/api.NewRouter.
	Handler http.Handler
	// Logger is used for lifecycle events (start, shutdown).
	Logger zerolog.Logger

	// ReadHeaderTimeout caps how long a client can dribble headers in.
	// Defaults to 10s if zero.
	ReadHeaderTimeout time.Duration
	// ShutdownTimeout caps how long the server waits for in-flight
	// requests to finish during graceful shutdown. Defaults to 15s.
	ShutdownTimeout time.Duration
	// ReadyHook, if set, is called once the listener is bound. It is
	// the hook the caller uses to flip /readyz to true.
	ReadyHook func()
}

// Server wraps an *http.Server and adds context-driven shutdown.
type Server struct {
	cfg Config
	srv *http.Server
}

// New constructs a Server.
func New(cfg Config) *Server {
	if cfg.ReadHeaderTimeout <= 0 {
		cfg.ReadHeaderTimeout = 10 * time.Second
	}
	if cfg.ShutdownTimeout <= 0 {
		cfg.ShutdownTimeout = 15 * time.Second
	}
	return &Server{cfg: cfg}
}

// Run starts the server and blocks until ctx is cancelled, at which
// point it asks the underlying http.Server to shut down gracefully.
// It returns the first non-server-closed error encountered.
func (s *Server) Run(ctx context.Context) error {
	s.srv = &http.Server{
		Addr:              s.cfg.Addr,
		Handler:           s.cfg.Handler,
		ReadHeaderTimeout: s.cfg.ReadHeaderTimeout,
		BaseContext:       func(_ net.Listener) context.Context { return ctx },
	}

	errCh := make(chan error, 1)
	go func() {
		s.cfg.Logger.Info().Str("addr", s.cfg.Addr).Msg("listening")
		if s.cfg.ReadyHook != nil {
			s.cfg.ReadyHook()
		}
		err := s.srv.ListenAndServe()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		if err != nil {
			return fmt.Errorf("server: listen: %w", err)
		}
		return nil
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), s.cfg.ShutdownTimeout)
		defer cancel()

		s.cfg.Logger.Info().Msg("shutting down")
		if err := s.srv.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("server: shutdown: %w", err)
		}
		// Drain any error that arrived during shutdown so we don't lose it.
		if err, ok := <-errCh; ok && err != nil {
			return fmt.Errorf("server: post-shutdown error: %w", err)
		}
		return nil
	}
}
