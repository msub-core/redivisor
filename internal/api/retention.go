package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/lee101570/redivisor/internal/inventory"
	"github.com/lee101570/redivisor/internal/retention"
)

// RetentionPreview is the function the handler calls for dry-run
// previews. The serve wiring passes a closure that runs
// retention.Apply with DryRun(); tests pass a recording fake.
type RetentionPreview func(ctx context.Context, instanceID string, policy retention.Policy) (retention.ApplyReport, error)

// RetentionHandler exposes the per-instance policy CRUD plus a
// /preview endpoint the dashboard hits before saving so the operator
// can see exactly which backups would be dropped.
type RetentionHandler struct {
	repo     *inventory.Repository
	policies *retention.Repository
	preview  RetentionPreview
}

// NewRetentionHandler wires the handler.
func NewRetentionHandler(
	repo *inventory.Repository,
	policies *retention.Repository,
	preview RetentionPreview,
) *RetentionHandler {
	return &RetentionHandler{repo: repo, policies: policies, preview: preview}
}

// Mount registers the endpoints under instances/{id}/retention.
func (h *RetentionHandler) Mount(parent chi.Router) {
	parent.Get("/instances/{id}/retention", h.get)
	parent.Put("/instances/{id}/retention", h.upsert)
	parent.Delete("/instances/{id}/retention", h.delete)
	parent.Post("/instances/{id}/retention/preview", h.previewHandler)
}

// --- DTOs ---

type policyDTO struct {
	ID          string `json:"id,omitempty"`
	InstanceID  string `json:"instance_id"`
	KeepDaily   int    `json:"keep_daily"`
	KeepWeekly  int    `json:"keep_weekly"`
	KeepMonthly int    `json:"keep_monthly"`
	CreatedAt   string `json:"created_at,omitempty"`
	UpdatedAt   string `json:"updated_at,omitempty"`
}

type upsertPolicyRequest struct {
	KeepDaily   *int `json:"keep_daily"`
	KeepWeekly  *int `json:"keep_weekly"`
	KeepMonthly *int `json:"keep_monthly"`
}

type previewDecisionDTO struct {
	RunID     string `json:"run_id"`
	CreatedAt string `json:"created_at"`
	Keep      bool   `json:"keep"`
	Reason    string `json:"reason"`
}

type previewDTO struct {
	Considered int                  `json:"considered"`
	Kept       int                  `json:"kept"`
	WouldDrop  int                  `json:"would_drop"`
	Decisions  []previewDecisionDTO `json:"decisions"`
}

// --- handlers ---

func (h *RetentionHandler) get(w http.ResponseWriter, r *http.Request) {
	instanceID := chi.URLParam(r, "id")
	if !h.instanceExists(w, r, instanceID) {
		return
	}
	stored, err := h.policies.GetByInstance(r.Context(), instanceID)
	if err != nil {
		if errors.Is(err, retention.ErrNotFound) {
			WriteError(w, r, http.StatusNotFound, "not_found", "no retention policy configured")
			return
		}
		WriteError(w, r, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	WriteJSON(w, r, http.StatusOK, toPolicyDTO(stored))
}

func (h *RetentionHandler) upsert(w http.ResponseWriter, r *http.Request) {
	instanceID := chi.URLParam(r, "id")
	if !h.instanceExists(w, r, instanceID) {
		return
	}
	policy, ok := h.readPolicy(w, r)
	if !ok {
		return
	}
	stored, err := h.policies.Upsert(r.Context(), retention.UpsertInput{
		InstanceID: instanceID,
		Policy:     policy,
	})
	if err != nil {
		WriteValidationError(w, r, err.Error(), nil)
		return
	}
	WriteJSON(w, r, http.StatusOK, toPolicyDTO(stored))
}

func (h *RetentionHandler) delete(w http.ResponseWriter, r *http.Request) {
	instanceID := chi.URLParam(r, "id")
	if !h.instanceExists(w, r, instanceID) {
		return
	}
	if err := h.policies.DeleteByInstance(r.Context(), instanceID); err != nil {
		if errors.Is(err, retention.ErrNotFound) {
			WriteError(w, r, http.StatusNotFound, "not_found", "no retention policy configured")
			return
		}
		WriteError(w, r, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *RetentionHandler) previewHandler(w http.ResponseWriter, r *http.Request) {
	instanceID := chi.URLParam(r, "id")
	if !h.instanceExists(w, r, instanceID) {
		return
	}
	policy, ok := h.readPolicy(w, r)
	if !ok {
		return
	}
	if h.preview == nil {
		WriteError(w, r, http.StatusServiceUnavailable, "preview_unavailable",
			"retention preview not wired in this deployment")
		return
	}
	report, err := h.preview(r.Context(), instanceID, policy)
	if err != nil {
		WriteError(w, r, http.StatusBadGateway, "preview_failed", err.Error())
		return
	}

	out := previewDTO{
		Considered: report.Considered,
		Kept:       report.Kept,
		WouldDrop:  report.Considered - report.Kept,
		Decisions:  make([]previewDecisionDTO, 0, len(report.Decisions)),
	}
	for _, d := range report.Decisions {
		out.Decisions = append(out.Decisions, previewDecisionDTO{
			RunID:     d.Snapshot.ID,
			CreatedAt: d.Snapshot.CreatedAt.UTC().Format(time.RFC3339Nano),
			Keep:      d.Keep,
			Reason:    d.Reason,
		})
	}
	WriteJSON(w, r, http.StatusOK, out)
}

// readPolicy parses the request body into a retention.Policy and
// applies the same defaults the repository does. Returns false after
// writing the appropriate error response.
func (h *RetentionHandler) readPolicy(w http.ResponseWriter, r *http.Request) (retention.Policy, bool) {
	var req upsertPolicyRequest
	if err := DecodeJSON(r, &req); err != nil {
		writeDecodeError(w, r, err)
		return retention.Policy{}, false
	}
	if req.KeepDaily == nil && req.KeepWeekly == nil && req.KeepMonthly == nil {
		WriteValidationError(w, r, "missing fields", map[string]string{
			"keep_daily":   "at least one keep_* field is required",
			"keep_weekly":  "at least one keep_* field is required",
			"keep_monthly": "at least one keep_* field is required",
		})
		return retention.Policy{}, false
	}
	policy := retention.Policy{}
	if req.KeepDaily != nil {
		policy.KeepDaily = *req.KeepDaily
	}
	if req.KeepWeekly != nil {
		policy.KeepWeekly = *req.KeepWeekly
	}
	if req.KeepMonthly != nil {
		policy.KeepMonthly = *req.KeepMonthly
	}
	return policy, true
}

func (h *RetentionHandler) instanceExists(w http.ResponseWriter, r *http.Request, id string) bool {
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

func toPolicyDTO(p *retention.StoredPolicy) policyDTO {
	return policyDTO{
		ID:          p.ID,
		InstanceID:  p.InstanceID,
		KeepDaily:   p.Policy.KeepDaily,
		KeepWeekly:  p.Policy.KeepWeekly,
		KeepMonthly: p.Policy.KeepMonthly,
		CreatedAt:   p.CreatedAt.UTC().Format(time.RFC3339Nano),
		UpdatedAt:   p.UpdatedAt.UTC().Format(time.RFC3339Nano),
	}
}
