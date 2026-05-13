package api

import (
	"context"
	"net/http"
	"sync/atomic"
	"time"
)

// Pinger is anything that can be probed cheaply for "still working?".
// internal/store.*Store satisfies it.
type Pinger interface {
	Ping(ctx context.Context) error
}

// HealthHandler exposes liveness and readiness endpoints.
//
//   - /healthz reports liveness — i.e. the process is up and serving.
//     It never depends on external state so a liveness probe never
//     declares a healthy server unhealthy due to a transient DB blip.
//   - /readyz reports readiness — i.e. the server can serve real
//     traffic. It pings every registered checker.
type HealthHandler struct {
	checkers []namedChecker
	ready    atomic.Bool
}

type namedChecker struct {
	name string
	p    Pinger
}

// NewHealthHandler constructs a HealthHandler. The ready flag starts
// false until SetReady(true) is called — typically right before the
// listener is opened.
func NewHealthHandler() *HealthHandler { return &HealthHandler{} }

// AddChecker registers a named readiness check. Name shows up in the
// /readyz response so operators can tell which dependency is down.
func (h *HealthHandler) AddChecker(name string, p Pinger) {
	h.checkers = append(h.checkers, namedChecker{name: name, p: p})
}

// SetReady toggles the global readiness state. The server flips it to
// true once startup is complete and back to false during graceful
// shutdown so load balancers stop sending traffic before connections
// are drained.
func (h *HealthHandler) SetReady(v bool) { h.ready.Store(v) }

// Live always returns 200 unless the process is going down hard.
func (h *HealthHandler) Live(w http.ResponseWriter, r *http.Request) {
	WriteJSON(w, r, http.StatusOK, map[string]string{"status": "ok"})
}

// Ready returns 200 only when every registered checker succeeds AND
// SetReady(true) has been called.
func (h *HealthHandler) Ready(w http.ResponseWriter, r *http.Request) {
	if !h.ready.Load() {
		WriteError(w, r, http.StatusServiceUnavailable, "not_ready", "server is not ready yet")
		return
	}

	results := make(map[string]string, len(h.checkers))
	allOK := true
	for _, c := range h.checkers {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		err := c.p.Ping(ctx)
		cancel()
		if err != nil {
			results[c.name] = "error: " + err.Error()
			allOK = false
		} else {
			results[c.name] = "ok"
		}
	}
	if !allOK {
		WriteJSON(w, r, http.StatusServiceUnavailable, results)
		return
	}
	WriteJSON(w, r, http.StatusOK, results)
}
