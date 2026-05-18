package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/lee101570/redivisor/internal/inventory"
	"github.com/lee101570/redivisor/internal/redisx"
)

// StatsHandler exposes the read-only observability endpoints — INFO
// commandstats and SLOWLOG GET — that the dashboard renders on the
// instance detail page. Mutating operations (SLOWLOG RESET, CONFIG
// RESETSTAT) are deliberately left out for the same reason DEL is
// missing from the keys browser: they ride in with the operator-role
// gate.
type StatsHandler struct {
	repo      *inventory.Repository
	connector Connector
}

// NewStatsHandler wires the handler. connector may be nil, in which
// case DefaultConnector is used.
func NewStatsHandler(repo *inventory.Repository, connector Connector) *StatsHandler {
	if connector == nil {
		connector = DefaultConnector
	}
	return &StatsHandler{repo: repo, connector: connector}
}

// Mount registers the two endpoints under instances/{id}. Mirrors the
// keys handler's mount-on-parent style so the resource hierarchy in
// the URL matches what the dashboard navigates.
func (h *StatsHandler) Mount(parent chi.Router) {
	parent.Get("/instances/{id}/commandstats", h.commandStats)
	parent.Get("/instances/{id}/slowlog", h.slowLog)
}

// --- DTOs ---

type commandStatDTO struct {
	Command       string  `json:"command"`
	Calls         int64   `json:"calls"`
	UsecTotal     int64   `json:"usec_total"`
	UsecPerCall   float64 `json:"usec_per_call"`
	RejectedCalls int64   `json:"rejected_calls"`
	FailedCalls   int64   `json:"failed_calls"`
}

type slowLogDTO struct {
	ID             int64    `json:"id"`
	AtUnixMillis   int64    `json:"at_unix_millis"`
	DurationMicros int64    `json:"duration_micros"`
	Command        string   `json:"command"`
	Args           []string `json:"args"`
	ClientAddr     string   `json:"client_addr,omitempty"`
	ClientName     string   `json:"client_name,omitempty"`
}

// --- handlers ---

const (
	// slowLogDefaultCount mirrors the redisx default; spelled out so
	// the OpenAPI doc matches what callers see.
	slowLogDefaultCount int64 = 50
	// slowLogMaxCount keeps a misconfigured client from asking for
	// 100k entries on a busy server. SLOWLOG GET is unbounded
	// server-side, and large payloads block the event loop while
	// they serialise.
	slowLogMaxCount int64 = 500
)

func (h *StatsHandler) commandStats(w http.ResponseWriter, r *http.Request) {
	client, ok := h.openClient(w, r)
	if !ok {
		return
	}
	defer client.Close()

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	stats, err := client.CommandStats(ctx)
	if err != nil {
		WriteError(w, r, http.StatusBadGateway, "stats_failed", err.Error())
		return
	}

	out := make([]commandStatDTO, 0, len(stats))
	for _, s := range stats {
		out = append(out, commandStatDTO{
			Command:       s.Command,
			Calls:         s.Calls,
			UsecTotal:     s.UsecTotal,
			UsecPerCall:   s.UsecPerCall,
			RejectedCalls: s.RejectedCalls,
			FailedCalls:   s.FailedCalls,
		})
	}
	WriteJSON(w, r, http.StatusOK, out)
}

func (h *StatsHandler) slowLog(w http.ResponseWriter, r *http.Request) {
	count := slowLogDefaultCount
	if raw := r.URL.Query().Get("count"); raw != "" {
		parsed, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || parsed <= 0 {
			WriteValidationError(w, r, "invalid query", map[string]string{
				"count": "must be a positive integer",
			})
			return
		}
		if parsed > slowLogMaxCount {
			parsed = slowLogMaxCount
		}
		count = parsed
	}

	client, ok := h.openClient(w, r)
	if !ok {
		return
	}
	defer client.Close()

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	entries, err := client.SlowLog(ctx, count)
	if err != nil {
		WriteError(w, r, http.StatusBadGateway, "slowlog_failed", err.Error())
		return
	}

	out := make([]slowLogDTO, 0, len(entries))
	for _, e := range entries {
		out = append(out, slowLogDTO{
			ID:             e.ID,
			AtUnixMillis:   e.At.UnixMilli(),
			DurationMicros: e.Duration.Microseconds(),
			Command:        e.Command,
			Args:           e.Args,
			ClientAddr:     e.ClientAddr,
			ClientName:     e.ClientName,
		})
	}
	WriteJSON(w, r, http.StatusOK, out)
}

// openClient is the shared "look up the instance, dial it, return the
// connected client" preamble both handlers need. Writes the
// appropriate error response and returns ok=false on failure so the
// caller can simply bail.
func (h *StatsHandler) openClient(w http.ResponseWriter, r *http.Request) (redisx.Client, bool) {
	id := chi.URLParam(r, "id")
	inst, creds, err := h.repo.GetByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, inventory.ErrNotFound) {
			WriteError(w, r, http.StatusNotFound, "not_found", "instance not found")
			return nil, false
		}
		WriteError(w, r, http.StatusInternalServerError, "internal_error", err.Error())
		return nil, false
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	client, err := h.connector.Connect(ctx, *inst, *creds)
	cancel()
	if err != nil {
		WriteError(w, r, http.StatusBadGateway, "connect_failed", err.Error())
		return nil, false
	}
	return client, true
}
