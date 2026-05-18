package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/lee101570/redivisor/internal/inventory"
	"github.com/lee101570/redivisor/internal/scheduler"
)

// SchedulesHandler exposes the per-instance backup-schedule CRUD.
// One schedule per instance — UPSERT semantics, no list of multiple
// schedules per instance.
//
// SchedulerReloader is the post-write hook we call so the running
// cron picks up changes without waiting for the next process restart.
// The serve wiring passes the live *scheduler.Scheduler; tests can
// pass a no-op or a recording fake.
type SchedulesHandler struct {
	repo     *inventory.Repository
	schedule *scheduler.Repository
	reload   SchedulerReloader
}

// SchedulerReloader is a tiny interface so this package doesn't have
// to take the whole *scheduler.Scheduler. After every successful
// write the handler calls Reload — that's how cron sees the change
// without a restart.
type SchedulerReloader interface {
	Reload(ctx context.Context) error
}

// NoopReloader is the placeholder SchedulerReloader for environments
// without a live scheduler (e.g. unit tests, the CLI-only mode).
type NoopReloader struct{}

// Reload is a no-op.
func (NoopReloader) Reload(context.Context) error { return nil }

// NewSchedulesHandler wires the handler.
func NewSchedulesHandler(
	repo *inventory.Repository,
	schedule *scheduler.Repository,
	reload SchedulerReloader,
) *SchedulesHandler {
	if reload == nil {
		reload = NoopReloader{}
	}
	return &SchedulesHandler{repo: repo, schedule: schedule, reload: reload}
}

// Mount registers the endpoints under instances/{id}/schedule.
func (h *SchedulesHandler) Mount(parent chi.Router) {
	parent.Get("/instances/{id}/schedule", h.get)
	parent.Put("/instances/{id}/schedule", h.upsert)
	parent.Delete("/instances/{id}/schedule", h.delete)
}

// --- DTOs ---

type scheduleDTO struct {
	ID               string  `json:"id"`
	InstanceID       string  `json:"instance_id"`
	CronExpr         string  `json:"cron_expr"`
	Enabled          bool    `json:"enabled"`
	TriggeredBy      string  `json:"triggered_by"`
	CreatedAt        string  `json:"created_at"`
	UpdatedAt        string  `json:"updated_at"`
	LastRunAt        *string `json:"last_run_at,omitempty"`
	LastRunStatus    string  `json:"last_run_status,omitempty"`
	LastRunError     string  `json:"last_run_error,omitempty"`
	NextRunAtRFC3339 *string `json:"next_run_at,omitempty"`
}

type upsertScheduleRequest struct {
	CronExpr    string `json:"cron_expr"`
	Enabled     *bool  `json:"enabled"`
	TriggeredBy string `json:"triggered_by"`
}

// --- handlers ---

func (h *SchedulesHandler) get(w http.ResponseWriter, r *http.Request) {
	instanceID := chi.URLParam(r, "id")
	if !h.instanceExists(w, r, instanceID) {
		return
	}
	sch, err := h.schedule.GetByInstance(r.Context(), instanceID)
	if err != nil {
		if errors.Is(err, scheduler.ErrNotFound) {
			WriteError(w, r, http.StatusNotFound, "not_found", "no schedule configured")
			return
		}
		WriteError(w, r, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	WriteJSON(w, r, http.StatusOK, h.toDTO(*sch))
}

func (h *SchedulesHandler) upsert(w http.ResponseWriter, r *http.Request) {
	instanceID := chi.URLParam(r, "id")
	if !h.instanceExists(w, r, instanceID) {
		return
	}

	var req upsertScheduleRequest
	if err := DecodeJSON(r, &req); err != nil {
		writeDecodeError(w, r, err)
		return
	}
	if req.CronExpr == "" {
		WriteValidationError(w, r, "invalid schedule", map[string]string{
			"cron_expr": "is required",
		})
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}

	sch, err := h.schedule.Upsert(r.Context(), scheduler.UpsertInput{
		InstanceID:  instanceID,
		CronExpr:    req.CronExpr,
		Enabled:     enabled,
		TriggeredBy: req.TriggeredBy,
	})
	if err != nil {
		if errors.Is(err, scheduler.ErrInvalidCron) {
			WriteValidationError(w, r, err.Error(), map[string]string{
				"cron_expr": "is not a valid 5-field cron expression",
			})
			return
		}
		WriteError(w, r, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}

	// Propagate the change to the running scheduler. Failures here
	// are logged in the scheduler itself and don't fail the request —
	// the row is committed regardless, and the next process restart
	// will reload everything cleanly.
	reloadCtx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	_ = h.reload.Reload(reloadCtx)
	cancel()

	WriteJSON(w, r, http.StatusOK, h.toDTO(*sch))
}

func (h *SchedulesHandler) delete(w http.ResponseWriter, r *http.Request) {
	instanceID := chi.URLParam(r, "id")
	if !h.instanceExists(w, r, instanceID) {
		return
	}
	if err := h.schedule.DeleteByInstance(r.Context(), instanceID); err != nil {
		if errors.Is(err, scheduler.ErrNotFound) {
			WriteError(w, r, http.StatusNotFound, "not_found", "no schedule configured")
			return
		}
		WriteError(w, r, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	reloadCtx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	_ = h.reload.Reload(reloadCtx)
	cancel()
	w.WriteHeader(http.StatusNoContent)
}

// instanceExists guards every handler with a quick "does this
// instance exist" check so 404s come from the parent resource rather
// than the schedule subresource. Returns false after writing the
// appropriate error response.
func (h *SchedulesHandler) instanceExists(w http.ResponseWriter, r *http.Request, id string) bool {
	if _, _, err := h.repo.GetByID(r.Context(), id); err != nil {
		if errors.Is(err, inventory.ErrNotFound) {
			WriteError(w, r, http.StatusNotFound, "not_found", "instance not found")
		} else {
			WriteError(w, r, http.StatusInternalServerError, "internal_error", err.Error())
		}
		return false
	}
	return true
}

func (h *SchedulesHandler) toDTO(s scheduler.Schedule) scheduleDTO {
	dto := scheduleDTO{
		ID:            s.ID,
		InstanceID:    s.InstanceID,
		CronExpr:      s.CronExpr,
		Enabled:       s.Enabled,
		TriggeredBy:   s.TriggeredBy,
		CreatedAt:     s.CreatedAt.UTC().Format(time.RFC3339Nano),
		UpdatedAt:     s.UpdatedAt.UTC().Format(time.RFC3339Nano),
		LastRunStatus: s.LastRunStatus,
		LastRunError:  s.LastRunError,
	}
	if s.LastRunAt != nil {
		t := s.LastRunAt.UTC().Format(time.RFC3339Nano)
		dto.LastRunAt = &t
	}
	// Best-effort next-fire timestamp from the running scheduler.
	// Disabled rows have no next; the field is omitted to make that
	// distinction obvious to the dashboard.
	if next, ok := h.reload.(interface{ NextFireFor(string) time.Time }); ok && s.Enabled {
		if when := next.NextFireFor(s.ID); !when.IsZero() {
			str := when.UTC().Format(time.RFC3339Nano)
			dto.NextRunAtRFC3339 = &str
		}
	}
	return dto
}
